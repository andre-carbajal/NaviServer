package server

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"naviserver/internal/domain"
	"naviserver/internal/storage"
)

func newFilesTestManager(t *testing.T) (*Manager, string) {
	t.Helper()
	root := t.TempDir()
	servers := filepath.Join(root, "servers")
	if err := os.MkdirAll(filepath.Join(servers, "server-one"), 0o755); err != nil {
		t.Fatal(err)
	}
	store, err := storage.NewGormStore(filepath.Join(root, "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err = store.SaveServer(&domain.Server{ID: "server-one", Name: "One", FolderName: "server-one", Status: "STOPPED", CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	return NewManager(servers, store, nil), filepath.Join(servers, "server-one")
}

func TestFileManagerKeepsOperationsInsideServerRoot(t *testing.T) {
	manager, serverRoot := newFilesTestManager(t)
	if err := os.MkdirAll(filepath.Join(serverRoot, "world"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(serverRoot, "world", "level.dat"), []byte("world"), 0o600); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(filepath.Dir(serverRoot), "outside.txt")
	if err := os.WriteFile(outside, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(serverRoot, "escape.txt")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	outsideDir := filepath.Join(filepath.Dir(serverRoot), "outside-dir")
	if err := os.MkdirAll(outsideDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outsideDir, "keep.txt"), []byte("keep directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outsideDir, filepath.Join(serverRoot, "escape-dir")); err != nil {
		t.Fatal(err)
	}

	for _, operation := range []struct {
		name string
		run  func() error
	}{
		{"parent traversal read", func() error { _, err := manager.ReadFile("server-one", "../../outside.txt"); return err }},
		{"absolute traversal write", func() error { return manager.WriteFile("server-one", "/../../outside.txt", []byte("changed")) }},
		{"symlink read", func() error { _, err := manager.ReadFile("server-one", "escape.txt"); return err }},
		{"symlink write", func() error { return manager.WriteFile("server-one", "escape.txt", []byte("changed")) }},
		{"symlink parent write", func() error { return manager.WriteFile("server-one", "escape-dir/new.txt", []byte("changed")) }},
		{"symlink upload", func() error {
			return manager.UploadFile("server-one", "escape.txt", bytes.NewReader([]byte("changed")))
		}},
		{"symlink parent upload", func() error {
			return manager.UploadFile("server-one", "escape-dir/new.txt", bytes.NewReader([]byte("changed")))
		}},
		{"symlink download", func() error {
			f, err := manager.DownloadFile("server-one", "escape.txt")
			if f != nil {
				_ = f.Close()
			}
			return err
		}},
		{"symlink directory list", func() error { _, err := manager.ListFiles("server-one", "escape-dir"); return err }},
		{"symlink directory create", func() error { return manager.CreateDirectory("server-one", "escape-dir/new-dir") }},
		{"symlink rename destination", func() error { return manager.RenameFile("server-one", "world/level.dat", "escape-dir/level.dat") }},
	} {
		t.Run(operation.name, func(t *testing.T) {
			if err := operation.run(); err == nil {
				t.Fatal("operation escaped the managed server tree")
			}
		})
	}
	if err := manager.DownloadDirectory("server-one", ".", io.Discard); err == nil {
		t.Fatal("directory archive followed or silently included a symlink")
	}
	if err := manager.DeleteFile("server-one", "/"); err == nil {
		t.Fatal("server root deletion was accepted")
	}
	if got, err := os.ReadFile(outside); err != nil || string(got) != "keep" {
		t.Fatalf("outside file changed: %q %v", got, err)
	}
	if got, err := os.ReadFile(filepath.Join(outsideDir, "keep.txt")); err != nil || string(got) != "keep directory" {
		t.Fatalf("outside directory file changed: %q %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(outsideDir, "new.txt")); !os.IsNotExist(err) {
		t.Fatalf("write through symlink parent reached outside tree: %v", err)
	}
	if got, err := manager.ReadFile("server-one", "world/level.dat"); err != nil || string(got) != "world" {
		t.Fatalf("normal nested read failed: %q %v", got, err)
	}
}

func TestFileManagerSupportsNormalFileOperations(t *testing.T) {
	manager, _ := newFilesTestManager(t)
	if err := manager.WriteFile("server-one", "/config/server.txt", []byte("before")); err != nil {
		t.Fatal(err)
	}
	if err := manager.UploadFile("server-one", "uploads/new.txt", bytes.NewReader([]byte("uploaded"))); err != nil {
		t.Fatal(err)
	}
	if err := manager.CreateDirectory("server-one", "empty"); err != nil {
		t.Fatal(err)
	}
	entries, err := manager.ListFiles("server-one", "/")
	if err != nil || len(entries) != 3 {
		t.Fatalf("root listing = %#v, %v", entries, err)
	}
	if err := manager.RenameFile("server-one", "config/server.txt", "config/renamed.txt"); err != nil {
		t.Fatal(err)
	}
	contents, err := manager.ReadFile("server-one", "config/renamed.txt")
	if err != nil || string(contents) != "before" {
		t.Fatalf("renamed file = %q, %v", contents, err)
	}
	file, err := manager.DownloadFile("server-one", "uploads/new.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	contents, err = io.ReadAll(file)
	if err != nil || string(contents) != "uploaded" {
		t.Fatalf("downloaded file = %q, %v", contents, err)
	}
}
