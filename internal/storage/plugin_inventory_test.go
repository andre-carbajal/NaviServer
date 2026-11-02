package storage

import (
	"bytes"
	"path/filepath"
	"testing"
)

func TestPluginInventoryDurableReplacement(t *testing.T) {
	db := filepath.Join(t.TempDir(), "db.sqlite")
	s, err := NewGormStore(db)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := s.LoadPluginInventory()
	if err != nil || len(payload) != 0 {
		t.Fatal("new inventory not empty")
	}
	if err = s.SavePluginInventory([]byte(`{"records":{"first":{}}}`)); err != nil {
		t.Fatal(err)
	}
	expected := []byte(`{"records":{},"removed":{"first":true}}`)
	if err = s.SavePluginInventory(expected); err != nil {
		t.Fatal(err)
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = NewGormStore(db)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	payload, err = s.LoadPluginInventory()
	if err != nil || !bytes.Equal(payload, expected) {
		t.Fatalf("inventory durability failed: %s %v", payload, err)
	}
}
