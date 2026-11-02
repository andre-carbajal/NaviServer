package runner

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"naviserver/internal/domain"
	"naviserver/internal/server"
	"naviserver/internal/storage"
)

type eulaRestartStdin struct{ writes int }

func (w *eulaRestartStdin) Write(data []byte) (int, error) {
	w.writes++
	return len(data), nil
}

func (*eulaRestartStdin) Close() error { return nil }

func TestRestartRequiresJavaEULABeforeStoppingRunningServer(t *testing.T) {
	root := t.TempDir()
	serversPath := filepath.Join(root, "servers")
	serverDir := filepath.Join(serversPath, "java-one")
	if err := os.MkdirAll(serverDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(serverDir, "eula.txt"), []byte("eula=false\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := storage.NewGormStore(filepath.Join(root, "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err = store.SaveServer(&domain.Server{
		ID: "java-one", Name: "Java", FolderName: "java-one", PluginID: "minecraft-java", TypeID: "minecraft-java",
		Loader: "paper", Status: "RUNNING", CreatedAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}

	supervisor := NewSupervisor(store, nil, nil, serversPath)
	stdin := &eulaRestartStdin{}
	process := &ActiveProcess{Stdin: stdin}
	supervisor.processes["java-one"] = process

	if err = supervisor.restartServerWithTimeout("java-one", time.Millisecond); !errors.Is(err, server.ErrJavaEULARequired) {
		t.Fatalf("restart error = %v, want EULA-required", err)
	}
	if stdin.writes != 0 || process.stopRequested || process.killRequested {
		t.Fatalf("restart touched the running process before consent: writes=%d process=%+v", stdin.writes, process)
	}
	stored, err := store.GetServerByID("java-one")
	if err != nil || stored.Status != "RUNNING" {
		t.Fatalf("restart changed server status: status=%q err=%v", stored.Status, err)
	}
}
