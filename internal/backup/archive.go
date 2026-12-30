package backup

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/nwaples/rardecode/v2"
)

// illegalFileNameChars matches characters illegal in Windows/Unix paths: / \ : * ? " < > |
var illegalFileNameChars = regexp.MustCompile(`[\\/:*?"<>|]`)

func unarchive(src, dest string) error {
	if strings.HasSuffix(strings.ToLower(src), ".zip") {
		return unarchiveZip(src, dest)
	}
	_, err := unarchiveRarWithLimit(src, dest, 0)
	return err
}

func validateArchiveEntryPath(rawName string) (string, error) {
	if strings.ContainsAny(rawName, "\\:") {
		return "", fmt.Errorf("illegal archive entry: %s", rawName)
	}
	cleanName := filepath.Clean(filepath.FromSlash(rawName))
	if cleanName == "." || cleanName == ".." || strings.HasPrefix(cleanName, ".."+string(os.PathSeparator)) || filepath.IsAbs(cleanName) {
		return "", fmt.Errorf("illegal archive entry: %s", rawName)
	}
	return cleanName, nil
}

func unarchiveRarWithLimit(src, dest string, maxExpanded uint64) ([]string, error) {
	reader, err := rardecode.OpenReader(src)
	if err != nil {
		return nil, fmt.Errorf("could not open archive: %w", err)
	}
	defer func() { _ = reader.Close() }()

	destClean := filepath.Clean(dest)
	if err := os.MkdirAll(destClean, 0o755); err != nil {
		return nil, err
	}

	var expanded uint64
	var entries []string
	for {
		header, err := reader.Next()
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil, err
		}

		if header.LinkType != 0 || header.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("illegal archive entry: %s", header.Name)
		}

		cleanName, err := validateArchiveEntryPath(header.Name)
		if err != nil {
			return nil, err
		}

		target := filepath.Join(destClean, cleanName)
		if !strings.HasPrefix(target, destClean+string(os.PathSeparator)) && target != destClean {
			return nil, fmt.Errorf("illegal archive entry: %s", header.Name)
		}

		entries = append(entries, filepath.ToSlash(cleanName))

		if header.IsDir {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return nil, err
			}
			continue
		}

		if maxExpanded > 0 && !header.UnKnownSize && header.UnPackedSize > 0 {
			if uint64(header.UnPackedSize) > maxExpanded-expanded {
				return nil, errors.New("backup archive exceeds the expanded size limit")
			}
		}

		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return nil, err
		}

		out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
		if err != nil {
			return nil, err
		}

		var srcReader io.Reader = reader
		if maxExpanded > 0 {
			remaining := maxExpanded - expanded
			if remaining > uint64(^uint64(0)>>1)-1 {
				remaining = uint64(^uint64(0)>>1) - 1
			}
			srcReader = io.LimitReader(reader, int64(remaining)+1)
		}

		copied, copyErr := io.Copy(out, srcReader)
		closeErr := out.Close()
		if copyErr != nil {
			return nil, copyErr
		}
		if closeErr != nil {
			return nil, closeErr
		}
		if maxExpanded > 0 {
			if uint64(copied) > maxExpanded-expanded {
				return nil, errors.New("backup archive exceeds the expanded size limit")
			}
			expanded += uint64(copied)
		}
	}

	return entries, nil
}

func unarchiveZip(src, dest string) error {
	return unarchiveZipContext(context.Background(), src, dest)
}

func unarchiveZipContext(ctx context.Context, src, dest string) error {
	return unarchiveZipContextWithLimit(ctx, src, dest, 0)
}

func unarchiveZipContextWithLimit(ctx context.Context, src, dest string, maxExpanded uint64) error {
	if ctx == nil {
		return errors.New("archive extraction context is unavailable")
	}
	r, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer r.Close()

	destClean := filepath.Clean(dest)
	if err := os.MkdirAll(destClean, 0755); err != nil {
		return err
	}

	var expanded uint64
	for _, entry := range r.File {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !entry.FileInfo().IsDir() {
			if maxExpanded > 0 && (entry.UncompressedSize64 > maxExpanded-expanded) {
				return errors.New("backup archive exceeds the expanded size limit")
			}
			expanded += entry.UncompressedSize64
		}
		name := filepath.Clean(entry.Name)
		if strings.ContainsAny(entry.Name, "\\:") || entry.Mode()&os.ModeSymlink != 0 || (!entry.FileInfo().IsDir() && !entry.Mode().IsRegular()) {
			return fmt.Errorf("illegal archive entry: %s", entry.Name)
		}
		if name == "." || strings.HasPrefix(name, "..") || filepath.IsAbs(name) {
			return fmt.Errorf("illegal archive entry: %s", entry.Name)
		}

		target := filepath.Join(destClean, name)
		if !strings.HasPrefix(target, destClean+string(os.PathSeparator)) && target != destClean {
			return fmt.Errorf("illegal archive entry: %s", entry.Name)
		}

		if entry.FileInfo().IsDir() {
			if err := os.MkdirAll(target, entry.Mode()); err != nil {
				return err
			}
			continue
		}

		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			return err
		}

		rc, err := entry.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, entry.Mode())
		if err != nil {
			rc.Close()
			return err
		}
		reader := io.Reader(backupContextReader{ctx: ctx, reader: rc})
		if entry.UncompressedSize64 < uint64(^uint64(0)>>1) {
			reader = io.LimitReader(reader, int64(entry.UncompressedSize64)+1)
		}
		copied, copyErr := io.Copy(out, reader)
		closeErr := out.Close()
		rc.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
		if uint64(copied) != entry.UncompressedSize64 {
			return errors.New("backup archive entry size does not match its header")
		}
	}

	return nil
}

type backupContextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r backupContextReader) Read(buffer []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(buffer)
}

func sanitizeFileName(name string) string {
	name = strings.ReplaceAll(name, " ", "_")
	// Allow most Unicode characters but remove path-illegal and potentially dangerous ones.
	sanitized := illegalFileNameChars.ReplaceAllString(name, "")

	// Truncate but avoid cutting in the middle of a multi-byte character
	if len(sanitized) > 100 {
		runes := []rune(sanitized)
		if len(runes) > 50 {
			sanitized = string(runes[:50])
		}
	}
	return sanitized
}
