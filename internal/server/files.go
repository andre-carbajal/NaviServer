package server

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type FileEntry struct {
	Name         string    `json:"name"`
	Path         string    `json:"path"`
	IsDirectory  bool      `json:"isDirectory"`
	Size         int64     `json:"size"`
	LastModified time.Time `json:"lastModified"`
}

func (m *Manager) openServerRoot(serverID string) (*os.Root, error) {
	srv, err := m.GetServer(serverID)
	if err != nil {
		return nil, err
	}
	if srv == nil {
		return nil, fmt.Errorf("server not found")
	}
	folder := srv.FolderName
	if folder == "" {
		folder = serverID
	}
	if folder == "" || folder == "." || folder == ".." || filepath.Base(folder) != folder || strings.ContainsAny(folder, `/\\`) {
		return nil, fmt.Errorf("invalid server folder")
	}

	// shortcut: os.Root does not fence bind mounts, so server trees must not contain untrusted mounted filesystems.
	servers, err := os.OpenRoot(m.ServersPath)
	if err != nil {
		return nil, err
	}
	defer servers.Close()
	before, err := servers.Lstat(folder)
	if err != nil {
		return nil, err
	}
	if !before.IsDir() || before.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("server folder is not a regular directory")
	}
	root, err := servers.OpenRoot(folder)
	if err != nil {
		return nil, err
	}
	after, err := root.Stat(".")
	if err != nil || !os.SameFile(before, after) {
		_ = root.Close()
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("server folder changed while opening")
	}
	return root, nil
}

func serverRelativePath(requestPath string) (string, error) {
	if strings.IndexByte(requestPath, 0) >= 0 {
		return "", fmt.Errorf("invalid path")
	}
	clean := path.Clean(strings.TrimLeft(strings.ReplaceAll(requestPath, `\`, "/"), "/"))
	if clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("access denied: path outside server directory")
	}
	local := filepath.FromSlash(clean)
	if filepath.IsAbs(local) || filepath.VolumeName(local) != "" {
		return "", fmt.Errorf("access denied: path outside server directory")
	}
	return local, nil
}

func (m *Manager) fileRoot(serverID, requestPath string) (*os.Root, string, error) {
	relative, err := serverRelativePath(requestPath)
	if err != nil {
		return nil, "", err
	}
	root, err := m.openServerRoot(serverID)
	if err != nil {
		return nil, "", err
	}
	return root, relative, nil
}

func (m *Manager) ListFiles(serverID, requestPath string) ([]FileEntry, error) {
	root, relative, err := m.fileRoot(serverID, requestPath)
	if err != nil {
		return nil, err
	}
	defer root.Close()

	info, err := root.Stat(relative)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("path is not a directory")
	}
	entries, err := fs.ReadDir(root.FS(), filepath.ToSlash(relative))
	if err != nil {
		return nil, err
	}
	base := filepath.ToSlash(relative)
	if base == "." {
		base = ""
	}
	files := make([]FileEntry, 0, len(entries))
	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil {
			continue
		}
		entryPath := path.Join(base, entry.Name())
		files = append(files, FileEntry{
			Name:         entry.Name(),
			Path:         "/" + entryPath,
			IsDirectory:  entry.IsDir(),
			Size:         info.Size(),
			LastModified: info.ModTime(),
		})
	}
	sort.Slice(files, func(i, j int) bool {
		if files[i].IsDirectory != files[j].IsDirectory {
			return files[i].IsDirectory
		}
		return strings.ToLower(files[i].Name) < strings.ToLower(files[j].Name)
	})
	return files, nil
}

func (m *Manager) ReadFile(serverID, requestPath string) ([]byte, error) {
	root, relative, err := m.fileRoot(serverID, requestPath)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	info, err := root.Stat(relative)
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		return nil, fmt.Errorf("cannot read directory")
	}
	if info.Size() > 10*1024*1024 {
		return nil, fmt.Errorf("file too large to read (max 10MB)")
	}
	return root.ReadFile(relative)
}

func (m *Manager) WriteFile(serverID, requestPath string, content []byte) error {
	root, relative, err := m.fileRoot(serverID, requestPath)
	if err != nil {
		return err
	}
	defer root.Close()
	if err := root.MkdirAll(filepath.Dir(relative), 0755); err != nil {
		return fmt.Errorf("failed to create directories: %w", err)
	}
	return root.WriteFile(relative, content, 0644)
}

func (m *Manager) CreateDirectory(serverID, requestPath string) error {
	root, relative, err := m.fileRoot(serverID, requestPath)
	if err != nil {
		return err
	}
	defer root.Close()
	return root.MkdirAll(relative, 0755)
}

func (m *Manager) DeleteFile(serverID, requestPath string) error {
	root, relative, err := m.fileRoot(serverID, requestPath)
	if err != nil {
		return err
	}
	defer root.Close()
	if relative == "." {
		return fmt.Errorf("cannot delete the server root")
	}
	return root.RemoveAll(relative)
}

func (m *Manager) RenameFile(serverID, oldPath, newPath string) error {
	root, oldRelative, err := m.fileRoot(serverID, oldPath)
	if err != nil {
		return err
	}
	defer root.Close()
	newRelative, err := serverRelativePath(newPath)
	if err != nil {
		return err
	}
	if oldRelative == "." || newRelative == "." {
		return fmt.Errorf("cannot rename the server root")
	}
	return root.Rename(oldRelative, newRelative)
}

func (m *Manager) DownloadFile(serverID, requestPath string) (io.ReadCloser, error) {
	root, relative, err := m.fileRoot(serverID, requestPath)
	if err != nil {
		return nil, err
	}
	f, err := root.Open(relative)
	_ = root.Close()
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	if info.IsDir() {
		_ = f.Close()
		return nil, fmt.Errorf("cannot download directory")
	}
	return f, nil
}

func (m *Manager) DownloadDirectory(serverID, requestPath string, w io.Writer) error {
	root, _, err := m.fileRoot(serverID, requestPath)
	if err != nil {
		return err
	}
	defer root.Close()
	return WriteDirectoryArchive(context.Background(), root, requestPath, w)
}

// WriteDirectoryArchive creates a symlink-rejecting zip from a path inside an
// already scoped server root. The caller owns the output size limit.
func WriteDirectoryArchive(ctx context.Context, root *os.Root, requestPath string, w io.Writer) error {
	if ctx == nil || root == nil || w == nil {
		return fmt.Errorf("directory archive is not configured")
	}
	relative, err := serverRelativePath(requestPath)
	if err != nil {
		return err
	}
	info, err := root.Stat(relative)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("path is not a directory")
	}

	archive := zip.NewWriter(w)
	walkRoot := filepath.ToSlash(relative)
	walkErr := fs.WalkDir(root.FS(), walkRoot, func(name string, entry fs.DirEntry, err error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err != nil {
			return err
		}
		if entry.Type()&fs.ModeSymlink != 0 {
			return fmt.Errorf("symbolic links cannot be included in a directory download")
		}
		if entry.IsDir() {
			return nil
		}
		zipName := name
		if walkRoot == "." {
			zipName = strings.TrimPrefix(name, "./")
		} else if name == walkRoot {
			return nil
		} else {
			zipName = strings.TrimPrefix(name, walkRoot+"/")
		}
		file, err := root.Open(filepath.FromSlash(name))
		if err != nil {
			return err
		}
		zipFile, err := archive.Create(zipName)
		if err != nil {
			_ = file.Close()
			return err
		}
		_, copyErr := io.Copy(zipFile, contextReader{ctx: ctx, reader: file})
		return errors.Join(copyErr, file.Close())
	})
	return errors.Join(walkErr, archive.Close())
}

type contextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r contextReader) Read(data []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(data)
}

func (m *Manager) UploadFile(serverID, requestPath string, content io.Reader) error {
	root, relative, err := m.fileRoot(serverID, requestPath)
	if err != nil {
		return err
	}
	defer root.Close()
	if err := root.MkdirAll(filepath.Dir(relative), 0755); err != nil {
		return fmt.Errorf("failed to create directories: %w", err)
	}
	file, err := root.OpenFile(relative, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0644)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(file, content)
	return errors.Join(copyErr, file.Close())
}
