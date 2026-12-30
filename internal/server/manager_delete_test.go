package server

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"naviserver/internal/domain"
)

func TestDeleteServerProtectsAgainstUnsafeFolderNames(t *testing.T) {
	for _, badName := range []string{"!!!", ".", ".."} {
		t.Run("unsafe_fallback_"+badName, func(t *testing.T) {
			manager, _ := newSettingsManagerForTest(t)
			sentinel := filepath.Join(manager.ServersPath, "keep-me.txt")
			if err := os.MkdirAll(manager.ServersPath, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(sentinel, []byte("safe"), 0o644); err != nil {
				t.Fatal(err)
			}

			srv := &domain.Server{
				ID:        "srv-unsafe",
				Name:      badName,
				Status:    "STOPPED",
				CreatedAt: time.Now(),
			}
			if err := manager.Store.SaveServer(srv); err != nil {
				t.Fatal(err)
			}
			if err := manager.DeleteServer(srv.ID); err != nil {
				t.Fatalf("expected safe ID fallback deletion to succeed, got %v", err)
			}
			if _, err := os.Stat(sentinel); err != nil {
				t.Fatalf("sentinel file inside ServersPath was affected: %v", err)
			}
			if got, err := manager.Store.GetServerByID(srv.ID); err != nil || got != nil {
				t.Fatalf("expected server DB record to be deleted, got %+v err=%v", got, err)
			}
		})
	}

	for _, badFolder := range []string{".", "..", "../escape"} {
		t.Run("unsafe_explicit_folder_"+badFolder, func(t *testing.T) {
			manager, _ := newSettingsManagerForTest(t)
			sentinel := filepath.Join(manager.ServersPath, "keep-me.txt")
			if err := os.MkdirAll(manager.ServersPath, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(sentinel, []byte("safe"), 0o644); err != nil {
				t.Fatal(err)
			}

			srv := &domain.Server{
				ID:         "srv-bad-folder",
				Name:       "Normal Name",
				FolderName: badFolder,
				Status:     "STOPPED",
				CreatedAt:  time.Now(),
			}
			if err := manager.Store.SaveServer(srv); err != nil {
				t.Fatal(err)
			}
			if err := manager.DeleteServer(srv.ID); err == nil {
				t.Fatalf("expected DeleteServer to reject unsafe folder %q", badFolder)
			}
			if _, err := os.Stat(sentinel); err != nil {
				t.Fatalf("sentinel file inside ServersPath was affected: %v", err)
			}
		})
	}
}
