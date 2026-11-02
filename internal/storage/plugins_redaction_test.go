package storage

import (
	"encoding/json"
	"io"
	"naviserver/internal/domain"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDatabaseErrorsDoNotLogPluginSecretValues(t *testing.T) {
	previous := os.Stdout
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = writer
	defer func() { os.Stdout = previous; _ = reader.Close(); _ = writer.Close() }()
	store, err := NewGormStore(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	record := &domain.Server{ID: "same", Name: "Server", PluginID: "plugin", TypeID: "game", Configuration: json.RawMessage(`{"secret":"do-not-log-this-secret"}`)}
	if err = store.SaveServer(record); err != nil {
		t.Fatal(err)
	}
	if err = store.SaveServer(record); err == nil {
		t.Fatal("expected duplicate error")
	}
	_ = writer.Close()
	os.Stdout = previous
	captured, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(captured), "do-not-log-this-secret") {
		t.Fatalf("SQL parameters leaked in error log")
	}
}
