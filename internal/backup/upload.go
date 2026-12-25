package backup

import (
	"archive/zip"
	"fmt"
	"io"
	"mime/multipart"
	"naviserver/internal/domain"
	"naviserver/internal/logging"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gen2brain/go-unarr"
	"github.com/google/uuid"
)

func (m *Manager) UploadBackup(file multipart.File, filename string, serverID string, userID string) error {
	if !strings.HasSuffix(filename, ".zip") && !strings.HasSuffix(filename, ".rar") {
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

	backupFileName := sanitizeFileName(filename)
	if filepath.Ext(backupFileName) == "" {
		if strings.HasSuffix(filename, ".rar") {
			backupFileName += ".rar"
		} else {
			backupFileName += ".zip"
		}
	}
	backupFilePath := filepath.Join(m.BackupsPath, backupFileName)

	if strings.HasSuffix(strings.ToLower(filename), ".zip") {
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
	_ = tempFile.Close()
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
	defer src.Close()

	dst, err := os.Create(dstPath)
	if err != nil {
		return err
	}
	defer dst.Close()

	_, err = io.Copy(dst, src)
	return err
}

func zipDirectory(sourceDir, targetPath string) error {
	newZipFile, err := os.Create(targetPath)
	if err != nil {
		return fmt.Errorf("could not create new zip file: %w", err)
	}
	defer newZipFile.Close()

	zipWriter := zip.NewWriter(newZipFile)
	defer zipWriter.Close()

	return filepath.Walk(sourceDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if path == sourceDir {
			return nil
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
			defer fileToZip.Close()
			if _, err = io.Copy(writer, fileToZip); err != nil {
				return err
			}
		}
		return nil
	})
}

func (m *Manager) processZipUpload(tempFilePath, targetPath string) error {
	r, err := zip.OpenReader(tempFilePath)
	if err != nil {
		return fmt.Errorf("failed to open zip file: %w", err)
	}
	defer r.Close()

	if len(r.File) == 0 {
		return fmt.Errorf("empty zip file")
	}

	validFiles := make([]*zip.File, 0, len(r.File))
	validNames := make([]string, 0, len(r.File))
	for _, f := range r.File {
		if strings.HasPrefix(f.Name, "__MACOSX") || strings.HasSuffix(f.Name, ".DS_Store") {
			continue
		}
		validFiles = append(validFiles, f)
		validNames = append(validNames, f.Name)
	}

	root := detectSingleRootDir(validNames)
	if root == "" {
		return copyFile(tempFilePath, targetPath)
	}

	outFile, err := os.Create(targetPath)
	if err != nil {
		return fmt.Errorf("failed to create target file: %w", err)
	}
	defer outFile.Close()

	w := zip.NewWriter(outFile)
	defer w.Close()

	for _, f := range validFiles {
		rc, err := f.Open()
		if err != nil {
			return err
		}

		newName := strings.TrimPrefix(filepath.ToSlash(f.Name), root)
		if newName == "" || newName == "/" {
			rc.Close()
			continue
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
			rc.Close()
			return err
		}

		_, err = io.Copy(target, rc)
		rc.Close()
		if err != nil {
			return err
		}
	}

	return nil
}

func (m *Manager) processArchiveUploadGeneric(tempFilePath, targetPath string) error {
	archive, err := unarr.NewArchive(tempFilePath)
	if err != nil {
		return fmt.Errorf("could not open archive: %w", err)
	}
	defer archive.Close()

	extractPath := filepath.Join(filepath.Dir(tempFilePath), "extracted")
	_ = os.MkdirAll(extractPath, 0755)

	files, err := archive.List()
	if err != nil {
		return fmt.Errorf("could not list archive contents: %w", err)
	}

	for _, f := range files {
		cleanName := filepath.Clean(f)
		if strings.Contains(cleanName, "..") || filepath.IsAbs(cleanName) {
			return fmt.Errorf("malicious archive entry: %s", f)
		}
	}

	if _, err := archive.Extract(extractPath); err != nil {
		return fmt.Errorf("could not extract archive: %w", err)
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
