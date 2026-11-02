package storage

import (
	"path/filepath"
	"testing"
	"time"
)

func TestContainerExecutionRecordPersistsAcrossStoreReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "server.db")
	store, err := NewGormStore(path)
	if err != nil {
		t.Fatal(err)
	}
	record := ContainerExecutionRecord{ServerID: "server-1", ExecutionID: "execution-1", ContainerID: "0123456789abcdef", ImageDigest: "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", State: "running", UpdatedAt: time.Now().UTC()}
	if err := store.SaveContainerExecution(record); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store, err = NewGormStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	loaded, err := store.GetContainerExecution(record.ServerID)
	if err != nil || loaded == nil || loaded.ExecutionID != record.ExecutionID || loaded.ContainerID != record.ContainerID || loaded.ImageDigest != record.ImageDigest || loaded.State != record.State {
		t.Fatalf("loaded record = %#v, %v", loaded, err)
	}
	rows, err := store.ListContainerExecutions()
	if err != nil || len(rows) != 1 || rows[0].ServerID != record.ServerID {
		t.Fatalf("list records = %#v, %v", rows, err)
	}
	if err := store.DeleteContainerExecution(record.ServerID, "other-execution"); err != nil {
		t.Fatal(err)
	}
	loaded, err = store.GetContainerExecution(record.ServerID)
	if err != nil || loaded == nil {
		t.Fatalf("wrong execution ID deleted record: %#v, %v", loaded, err)
	}
	if err := store.DeleteContainerExecution(record.ServerID, record.ExecutionID); err != nil {
		t.Fatal(err)
	}
	loaded, err = store.GetContainerExecution(record.ServerID)
	if err != nil || loaded != nil {
		t.Fatalf("record remained after scoped delete: %#v, %v", loaded, err)
	}
}

func TestContainerExecutionPersistenceRejectsIncompleteIdentity(t *testing.T) {
	store, err := NewGormStore(filepath.Join(t.TempDir(), "server.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.SaveContainerExecution(ContainerExecutionRecord{ServerID: "server-1"}); err == nil {
		t.Fatal("accepted incomplete runtime ownership record")
	}
}
