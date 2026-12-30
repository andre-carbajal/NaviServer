package backup

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"naviserver/internal/domain"
	"naviserver/internal/logging"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
)

const maxBackupUploadExpandedBytes uint64 = 16 << 30

func (m *Manager) UploadBackup(file multipart.File, filename string, serverID string, userID string) error {
	ext := strings.ToLower(filepath.Ext(filename))
	if ext != ".zip" && ext != ".rar" {
		return fmt.Errorf("invalid file type, only .zip and .rar are supported")
	}

	if err := os.MkdirAll(m.BackupsPath, 0755); err != nil {
		return fmt.Errorf("could not create backups directory: %w", err)
	}

	tempDir, tempFilePath, err := stageUploadedFile(file)
	if err != nil {
		return err
	}
	defer os.RemoveAll(tempDir)

	backupFileName := sanitizeFileName(filepath.Base(filename))
	if backupFileName == "" || backupFileName == "." || backupFileName == ".." {
		return fmt.Errorf("invalid backup filename")
	}
	// Both .zip and .rar uploads are persisted as normalized .zip archives.
	backupFileName = strings.TrimSuffix(backupFileName, filepath.Ext(backupFileName)) + ".zip"
	backupFilePath := filepath.Join(m.BackupsPath, backupFileName)

	if ext == ".zip" {
		if err := m.processZipUpload(tempFilePath, backupFilePath); err != nil {
			return err
		}
	} else {
		if err := m.processArchiveUploadGeneric(tempFilePath, backupFilePath); err != nil {
			return err
		}
	}

	info, err := os.Stat(backupFilePath)
	if err != nil {
		return err
	}

	backup := &domain.Backup{
		ID:        uuid.New().String(),
		Name:      backupFileName,
		FileName:  backupFileName,
		ServerID:  serverID,
		Size:      info.Size(),
		CreatedAt: time.Now(),
		CreatedBy: userID,
	}

	if err := m.Store.SaveBackup(backup); err != nil {
		return err
	}

	if serverID != "" {
		if err := m.applyBackupLimit(serverID); err != nil {
			logging.Component("backup").Warn("backup limit enforcement failed", "server_id", serverID, "err", err)
		}
	}

	return nil
}

func stageUploadedFile(file multipart.File) (string, string, error) {
	tempDir, err := os.MkdirTemp("", "backup-upload-")
	if err != nil {
		return "", "", fmt.Errorf("could not create temp dir: %w", err)
	}

	tempFile, err := os.CreateTemp(tempDir, "backup-*.tmp")
	if err != nil {
		_ = os.RemoveAll(tempDir)
		return "", "", fmt.Errorf("could not create temp file: %w", err)
	}

	if _, err := io.Copy(tempFile, file); err != nil {
		_ = tempFile.Close()
		_ = os.RemoveAll(tempDir)
		return "", "", fmt.Errorf("could not save uploaded file: %w", err)
	}
	tempFilePath := tempFile.Name()
	if err := tempFile.Close(); err != nil {
		_ = os.RemoveAll(tempDir)
		return "", "", fmt.Errorf("could not close temp file: %w", err)
	}
	return tempDir, tempFilePath, nil
}

// detectSingleRootDir returns the shared top-level directory prefix (including
// trailing slash) when every entry resides under a single top-level folder, or
// an empty string otherwise.
func detectSingleRootDir(names []string) string {
	if len(names) == 0 {
		return ""
	}
	parts := strings.Split(filepath.ToSlash(names[0]), "/")
	if len(parts) <= 1 || parts[0] == "" {
		return ""
	}
	candidateRoot := parts[0] + "/"
	for _, name := range names {
		if !strings.HasPrefix(filepath.ToSlash(name), candidateRoot) {
			return ""
		}
	}
	return candidateRoot
}

func copyFile(srcPath, dstPath string) error {
	src, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer func() { _ = src.Close() }()

	dst, err := os.Create(dstPath)
	if err != nil {
		return err
	}

	_, copyErr := io.Copy(dst, src)
	closeErr := dst.Close()
	if copyErr != nil {
		_ = os.Remove(dstPath)
		return copyErr
	}
	if closeErr != nil {
		_ = os.Remove(dstPath)
		return closeErr
	}
	return nil
}

func zipDirectory(sourceDir, targetPath string) error {
	newZipFile, err := os.Create(targetPath)
	if err != nil {
		return fmt.Errorf("could not create new zip file: %w", err)
	}

	zipWriter := zip.NewWriter(newZipFile)
	walkErr := filepath.Walk(sourceDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if path == sourceDir {
			return nil
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("symlinks are not allowed in backup archives: %s", path)
		}
		relPath, err := filepath.Rel(sourceDir, path)
		if err != nil {
			return err
		}

		header, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		header.Name = filepath.ToSlash(relPath)

		if info.IsDir() {
			header.Name += "/"
		} else {
			header.Method = zip.Deflate
		}

		writer, err := zipWriter.CreateHeader(header)
		if err != nil {
			return err
		}

		if !info.IsDir() {
			fileToZip, err := os.Open(path)
			if err != nil {
				return err
			}
			_, copyErr := io.Copy(writer, fileToZip)
			closeErr := fileToZip.Close()
			if copyErr != nil {
				return copyErr
			}
			if closeErr != nil {
				return closeErr
			}
		}
		return nil
	})

	zipCloseErr := zipWriter.Close()
	fileCloseErr := newZipFile.Close()
	if walkErr != nil {
		_ = os.Remove(targetPath)
		return walkErr
	}
	if zipCloseErr != nil {
		_ = os.Remove(targetPath)
		return zipCloseErr
	}
	if fileCloseErr != nil {
		_ = os.Remove(targetPath)
		return fileCloseErr
	}
	return nil
}

func validateUploadedZipEntries(files []*zip.File) ([]*zip.File, []string, error) {
	validFiles := make([]*zip.File, 0, len(files))
	validNames := make([]string, 0, len(files))
	var expanded uint64

	for _, f := range files {
		if strings.HasPrefix(f.Name, "__MACOSX") || strings.HasSuffix(f.Name, ".DS_Store") {
			continue
		}
		if f.Mode()&os.ModeSymlink != 0 || (!f.FileInfo().IsDir() && !f.Mode().IsRegular()) {
			return nil, nil, fmt.Errorf("illegal archive entry: %s", f.Name)
		}
		if _, err := validateArchiveEntryPath(f.Name); err != nil {
			return nil, nil, err
		}
		if !f.FileInfo().IsDir() {
			if f.UncompressedSize64 > maxBackupUploadExpandedBytes-expanded {
				return nil, nil, errors.New("backup archive exceeds the expanded size limit")
			}
			expanded += f.UncompressedSize64
		}
		validFiles = append(validFiles, f)
		validNames = append(validNames, f.Name)
	}
	return validFiles, validNames, nil
}

func (m *Manager) processZipUpload(tempFilePath, targetPath string) error {
	r, err := zip.OpenReader(tempFilePath)
	if err != nil {
		return fmt.Errorf("failed to open zip file: %w", err)
	}
	defer func() { _ = r.Close() }()

	if len(r.File) == 0 {
		return fmt.Errorf("empty zip file")
	}

	validFiles, validNames, err := validateUploadedZipEntries(r.File)
	if err != nil {
		return err
	}
	if len(validFiles) == 0 {
		return fmt.Errorf("empty zip file")
	}

	root := detectSingleRootDir(validNames)
	if root == "" {
		return copyFile(tempFilePath, targetPath)
	}

	outFile, err := os.Create(targetPath)
	if err != nil {
		return fmt.Errorf("failed to create target file: %w", err)
	}

	w := zip.NewWriter(outFile)
	var writeErr error
	for _, f := range validFiles {
		if writeErr = copyNormalizedZipEntry(w, f, root); writeErr != nil {
			break
		}
	}

	zipCloseErr := w.Close()
	fileCloseErr := outFile.Close()
	if writeErr != nil {
		_ = os.Remove(targetPath)
		return writeErr
	}
	if zipCloseErr != nil {
		_ = os.Remove(targetPath)
		return zipCloseErr
	}
	if fileCloseErr != nil {
		_ = os.Remove(targetPath)
		return fileCloseErr
	}
	return nil
}

func copyNormalizedZipEntry(w *zip.Writer, f *zip.File, root string) error {
	newName := strings.TrimPrefix(filepath.ToSlash(f.Name), root)
	if newName == "" || newName == "/" {
		return nil
	}

	rc, err := f.Open()
	if err != nil {
		return err
	}

	header := f.FileHeader
	header.Name = newName
	if f.FileInfo().IsDir() {
		if !strings.HasSuffix(header.Name, "/") {
			header.Name += "/"
		}
	} else {
		header.Method = zip.Deflate
	}

	target, err := w.CreateHeader(&header)
	if err != nil {
		_ = rc.Close()
		return err
	}

	var reader io.Reader = rc
	if f.UncompressedSize64 < uint64(^uint64(0)>>1) {
		reader = io.LimitReader(rc, int64(f.UncompressedSize64)+1)
	}
	copied, copyErr := io.Copy(target, reader)
	closeErr := rc.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	if !f.FileInfo().IsDir() && uint64(copied) != f.UncompressedSize64 {
		return errors.New("backup archive entry size does not match its header")
	}
	return nil
}

func (m *Manager) processArchiveUploadGeneric(tempFilePath, targetPath string) error {
	extractPath := filepath.Join(filepath.Dir(tempFilePath), "extracted")
	files, err := unarchiveRarWithLimit(tempFilePath, extractPath, maxBackupUploadExpandedBytes)
	if err != nil {
		return err
	}

	sourceDir := extractPath
	if root := detectSingleRootDir(files); root != "" {
		sourceDir = filepath.Join(extractPath, strings.TrimSuffix(root, "/"))
	}

	if !strings.HasSuffix(targetPath, ".zip") {
		targetPath = strings.TrimSuffix(targetPath, filepath.Ext(targetPath)) + ".zip"
	}
	return zipDirectory(sourceDir, targetPath)
}
