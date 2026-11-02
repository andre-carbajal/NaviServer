package plugins

import (
	"errors"
	sdk "github.com/andre-carbajal/NaviServer/plugin-sdk"
	"naviserver/internal/storage"
	"path/filepath"
	"testing"
)

func TestSQLiteInventoryImportsLegacyAndPersistsPolicyRemoval(t *testing.T) {
	root := t.TempDir()
	store, err := storage.NewGormStore(filepath.Join(root, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	dir := filepath.Join(root, "plugins")
	legacy, err := NewManager(dir)
	if err != nil {
		t.Fatal(err)
	}
	manifest := sdk.Manifest{ID: "java", Version: "1.0.0"}
	if err = legacy.RegisterBuiltin(manifest, "builtin"); err != nil {
		t.Fatal(err)
	}
	if err = legacy.UseInventoryStore(store); err != nil {
		t.Fatal(err)
	}
	if err = legacy.SetPolicy("java", true, 12); err != nil {
		t.Fatal(err)
	}
	fresh, err := NewManager(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err = fresh.UseInventoryStore(store); err != nil {
		t.Fatal(err)
	}
	records := fresh.List()
	if len(records) != 1 || !records[0].UpdatePolicy.Automatic || records[0].UpdatePolicy.IntervalHours != 12 {
		t.Fatal("SQLite policy not authoritative after restart")
	}
	if err = fresh.Remove("java"); err != nil {
		t.Fatal(err)
	}
	again, err := NewManager(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err = again.UseInventoryStore(store); err != nil {
		t.Fatal(err)
	}
	if err = again.RegisterBuiltin(manifest, "builtin"); err != nil {
		t.Fatal(err)
	}
	if len(again.List()) != 0 {
		t.Fatal("SQLite tombstone lost; stale JSON resurrected removed plugin")
	}
}

type failingInventory struct{}

func (failingInventory) LoadPluginInventory() ([]byte, error) { return nil, nil }
func (failingInventory) SavePluginInventory([]byte) error {
	return errors.New("durable write unavailable")
}
func TestInventoryBindingFailureDoesNotReplaceExisting(t *testing.T) {
	m, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err = m.RegisterBuiltin(sdk.Manifest{ID: "java", Version: "1.0.0"}, "builtin"); err != nil {
		t.Fatal(err)
	}
	if err = m.UseInventoryStore(failingInventory{}); err == nil {
		t.Fatal("failed binding accepted")
	}
	if len(m.List()) != 1 || m.InventoryStore != nil {
		t.Fatal("binding failure mutated active inventory")
	}
}
