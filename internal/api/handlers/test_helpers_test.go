package handlers

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"naviserver/internal/domain"
	"naviserver/internal/server"
	"naviserver/internal/storage"
)

func newTestServerHandler(t *testing.T) (*ServerHandler, *storage.GormStore, string) {
	t.Helper()
	tempDir := t.TempDir()
	dbPath := filepath.Join(tempDir, "test.db")
	serversPath := filepath.Join(tempDir, "servers")
	store, err := storage.NewGormStore(dbPath)
	if err != nil {
		t.Fatalf("failed to create store: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	manager := server.NewManager(serversPath, store)
	handler := &ServerHandler{
		BaseHandler: &BaseHandler{
			Manager: manager,
			Store:   store,
		},
	}
	return handler, store, serversPath
}

func saveTestServer(t *testing.T, store *storage.GormStore, status string) *domain.Server {
	t.Helper()
	srv := &domain.Server{
		ID:         "srv-1",
		Name:       "Test Server",
		FolderName: "test-server",
		Version:    "1.21.1",
		Port:       25565,
		Status:     status,
		CreatedAt:  time.Now(),
	}
	if err := store.SaveServer(srv); err != nil {
		t.Fatalf("failed to save server: %v", err)
	}
	return srv
}

func ensureTestServerDir(t *testing.T, serversPath, folderName string) string {
	t.Helper()
	dir := filepath.Join(serversPath, folderName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}
