package recipes

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const (
	MaxArchiveEntries  = 10000
	MaxExpandedArchive = uint64(2 << 30)
)

type archiveLimits struct {
	entries  int
	expanded uint64
}

func ExtractArchive(data []byte, format, destination string) error {
	if int64(len(data)) > MaxArtifactBytes {
		return errors.New("archive exceeds the compressed size limit")
	}
	return extractArchive(data, format, destination, archiveLimits{entries: MaxArchiveEntries, expanded: MaxExpandedArchive})
}

func extractArchive(data []byte, format, destination string, limits archiveLimits) (err error) {
	if format != "zip" && format != "tar.gz" {
		return errors.New("unsupported archive format")
	}
	if err := os.Mkdir(destination, 0700); err != nil {
		return fmt.Errorf("create operation-owned extraction directory: %w", err)
	}
	defer func() {
		if err != nil {
			_ = os.RemoveAll(destination)
		}
	}()
	root, err := filepath.EvalSymlinks(destination)
	if err != nil {
		return err
	}
	if format == "zip" {
		return extractZip(data, root, limits)
	}
	return extractTarGz(data, root, limits)
}

func extractZip(data []byte, root string, limits archiveLimits) error {
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return errors.New("invalid ZIP archive")
	}
	if len(reader.File) > limits.entries {
		return errors.New("archive contains too many entries")
	}
	seen := map[string]bool{}
	var total uint64
	for _, file := range reader.File {
		name := strings.TrimSuffix(file.Name, "/")
		if !safeRelativePath(name) || seen[name] {
			return errors.New("archive contains an unsafe or duplicate path")
		}
		seen[name] = true
		isDir := file.FileInfo().IsDir()
		if strings.HasSuffix(file.Name, "/") != isDir || file.Mode()&os.ModeSymlink != 0 || (!isDir && !file.Mode().IsRegular()) {
			return errors.New("archive contains a symlink or special file")
		}
		if isDir {
			if file.UncompressedSize64 != 0 {
				return errors.New("archive directory contains data")
			}
			if err := makeArchiveDirectory(root, name); err != nil {
				return err
			}
			continue
		}
		if !withinLimit(total, file.UncompressedSize64, limits.expanded) {
			return errors.New("archive exceeds the expanded size limit")
		}
		source, err := file.Open()
		if err != nil {
			return errors.New("cannot read archive entry")
		}
		mode := safeFileMode(file.Mode())
		written, err := writeArchiveFile(root, name, source, file.UncompressedSize64, mode, limits.expanded-total)
		closeErr := source.Close()
		if err != nil || closeErr != nil || written != file.UncompressedSize64 {
			return errors.New("archive entry size or contents are invalid")
		}
		total += written
	}
	return nil
}

func extractTarGz(data []byte, root string, limits archiveLimits) error {
	compressed, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return errors.New("invalid gzip archive")
	}
	defer compressed.Close()
	reader := tar.NewReader(compressed)
	seen := map[string]bool{}
	var total uint64
	entries := 0
	for {
		header, err := reader.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return errors.New("invalid tar archive")
		}
		entries++
		if entries > limits.entries {
			return errors.New("archive contains too many entries")
		}
		name := strings.TrimSuffix(header.Name, "/")
		if !safeRelativePath(name) || seen[name] {
			return errors.New("archive contains an unsafe or duplicate path")
		}
		seen[name] = true
		switch header.Typeflag {
		case tar.TypeDir:
			if header.Size != 0 {
				return errors.New("archive directory contains data")
			}
			if err := makeArchiveDirectory(root, name); err != nil {
				return err
			}
		case tar.TypeReg, tar.TypeRegA:
			if header.Size < 0 || !withinLimit(total, uint64(header.Size), limits.expanded) {
				return errors.New("archive exceeds the expanded size limit")
			}
			written, err := writeArchiveFile(root, name, reader, uint64(header.Size), safeFileMode(os.FileMode(header.Mode)), limits.expanded-total)
			if err != nil || written != uint64(header.Size) {
				return errors.New("archive entry size or contents are invalid")
			}
			total += written
		default:
			return errors.New("archive contains a symlink or special file")
		}
	}
}

func withinLimit(current, size, limit uint64) bool {
	return size <= limit && current <= limit-size
}

func safeFileMode(mode os.FileMode) os.FileMode {
	permissions := mode.Perm() & 0755
	if permissions == 0 {
		permissions = 0600
	}
	return permissions
}

func makeArchiveDirectory(root, name string) error {
	target, err := archivePath(root, name)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(target, 0700); err != nil {
		return errors.New("cannot create archive directory")
	}
	return nil
}

func writeArchiveFile(root, name string, source io.Reader, size uint64, mode os.FileMode, remaining uint64) (uint64, error) {
	if size > remaining {
		return 0, errors.New("archive entry exceeds extraction limit")
	}
	target, err := archivePath(root, name)
	if err != nil {
		return 0, err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		return 0, errors.New("cannot create archive parent directory")
	}
	file, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return 0, errors.New("archive entry conflicts with an existing path")
	}
	written, copyErr := io.Copy(file, io.LimitReader(source, int64(size)+1))
	closeErr := file.Close()
	if copyErr != nil || closeErr != nil || written < 0 || uint64(written) > size {
		return 0, errors.New("cannot write archive entry")
	}
	return uint64(written), nil
}

func archivePath(root, name string) (string, error) {
	if !safeRelativePath(name) || path.Clean(name) != name {
		return "", errors.New("archive path escapes extraction root")
	}
	target := filepath.Join(root, filepath.FromSlash(name))
	relative, err := filepath.Rel(root, target)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) || filepath.IsAbs(relative) {
		return "", errors.New("archive path escapes extraction root")
	}
	return target, nil
}
