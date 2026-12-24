package main

import (
	"context"
	"encoding/json"
	"naviserver/internal/domain"
	"naviserver/internal/plugins"
	"naviserver/internal/runner"
	"naviserver/internal/storage"
	"naviserver/internal/ws"
	"os"
	"path/filepath"
	"testing"
	"time"

	sdk "github.com/andre-carbajal/NaviServer/plugin-sdk"
)

func snapshotFixture(t *testing.T) (string, *runner.Supervisor, *storage.GormStore) {
	t.Helper()
	root := t.TempDir()
	store, err := storage.NewGormStore(filepath.Join(root, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	supervisor := runner.NewSupervisor(store, nil, ws.NewHubManager(10), filepath.Join(root, "servers"))
	for i, id := range []string{"one", "two"} {
		record := &domain.Server{ID: id, Name: id, FolderName: "folder-" + id, PluginID: "fixture", TypeID: "game", Configuration: json.RawMessage(`{"schema":"old"}`), Consent: json.RawMessage(`[{"id":"license","version":"current","acceptedAt":"now","userId":"admin"}]`), Version: "1.0.0", JavaVersion: 21, Endpoints: []sdk.Endpoint{{Name: "game", Protocol: "udp", Port: 19132 + i}}, Status: "STOPPED", CreatedAt: time.Now(), AutoBackupMaxBackups: 7}
		if err = store.SaveServer(record); err != nil {
			t.Fatal(err)
		}
		dir := supervisor.Context(record).Directory
		if err = os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(dir, "world.dat"), []byte("old-world-"+id), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return root, supervisor, store
}
func mutateSnapshotFixture(t *testing.T, s *runner.Supervisor, store *storage.GormStore) {
	t.Helper()
	records, err := store.ServersForPlugin("fixture")
	if err != nil {
		t.Fatal(err)
	}
	for i, record := range records {
		record.Configuration = json.RawMessage(`{"schema":"new"}`)
		record.Version = "2.0.0"
		record.JavaVersion = 25
		record.Endpoints = []sdk.Endpoint{{Name: "game", Protocol: "udp", Port: 19200 + i}}
		if err = store.RestorePluginSnapshots("fixture", []domain.Server{record}); err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(s.Context(&record).Directory, "world.dat"), []byte("new-world-"+record.ID), 0600); err != nil {
			t.Fatal(err)
		}
	}
}
func assertSnapshotState(t *testing.T, s *runner.Supervisor, store *storage.GormStore, old bool) {
	t.Helper()
	records, err := store.ServersForPlugin("fixture")
	if err != nil || len(records) != 2 {
		t.Fatalf("snapshot lost records %v", err)
	}
	for _, record := range records {
		schema, world, runtimeVersion := "new", "new-world-", 25
		portLow := 19200
		if old {
			schema, world, runtimeVersion = "old", "old-world-", 21
			portLow = 19132
		}
		if string(record.Configuration) != `{"schema":"`+schema+`"}` || record.JavaVersion != runtimeVersion || record.TypeID != "game" || record.FolderName != "folder-"+record.ID || len(record.Endpoints) != 1 || record.Endpoints[0].Port < portLow || record.Endpoints[0].Port > portLow+1 || len(record.Consent) == 0 || record.AutoBackupMaxBackups != 7 {
			t.Fatalf("snapshot metadata mismatch %+v config=%s consent=%s", record, record.Configuration, record.Consent)
		}
		b, err := os.ReadFile(filepath.Join(s.Context(&record).Directory, "world.dat"))
		if err != nil || string(b) != world+record.ID {
			t.Fatalf("snapshot world mismatch %q %v", b, err)
		}
	}
}
func TestPluginSnapshotRollbackPreservesTwoInstancesAndHiddenFields(t *testing.T) {
	root, s, store := snapshotFixture(t)
	callback := snapshotCallback(root, s, store)
	snapshot, err := callback(context.Background(), "fixture", "1.0.0", "2.0.0", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")
	if err != nil {
		t.Fatal(err)
	}
	mutateSnapshotFixture(t, s, store)
	if err = snapshot.Rollback(); err != nil {
		t.Fatal(err)
	}
	assertSnapshotState(t, s, store, true)
}
func TestCommittedSnapshotSupportsDataDowngradeBeforeActivationAndRollback(t *testing.T) {
	root, s, store := snapshotFixture(t)
	callback := snapshotCallback(root, s, store)
	first, err := callback(context.Background(), "fixture", "1.0.0", "2.0.0", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")
	if err != nil {
		t.Fatal(err)
	}
	if err = first.Commit(); err != nil {
		t.Fatal(err)
	}
	if err = first.Finalize(); err != nil {
		t.Fatal(err)
	}
	mutateSnapshotFixture(t, s, store)
	downgrade, err := callback(context.Background(), "fixture", "2.0.0", "1.0.0", "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb")
	if err != nil {
		t.Fatal(err)
	}
	if err = downgrade.Activate(); err != nil {
		t.Fatal(err)
	}
	assertSnapshotState(t, s, store, true)
	if err = downgrade.Rollback(); err != nil {
		t.Fatal(err)
	}
	assertSnapshotState(t, s, store, false)
}
func TestIncompleteTargetSnapshotCannotChangeValidCurrentData(t *testing.T) {
	for _, kind := range []string{"missing-folder", "missing-configurations", "missing-target", "wrong-version", "duplicate-record"} {
		t.Run(kind, func(t *testing.T) {
			root, s, store := snapshotFixture(t)
			callback := snapshotCallback(root, s, store)
			first, err := callback(context.Background(), "fixture", "1.0.0", "2.0.0", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")
			if err != nil {
				t.Fatal(err)
			}
			if err = first.Commit(); err != nil {
				t.Fatal(err)
			}
			if err = first.Finalize(); err != nil {
				t.Fatal(err)
			}
			target := filepath.Join(root, "plugin-data-snapshots", "fixture", "1.0.0")
			switch kind {
			case "missing-folder":
				if err = os.RemoveAll(filepath.Join(target, "two")); err != nil {
					t.Fatal(err)
				}
			case "missing-configurations":
				raw, err := os.ReadFile(filepath.Join(target, "snapshot.json"))
				if err != nil {
					t.Fatal(err)
				}
				var meta map[string]any
				if err = json.Unmarshal(raw, &meta); err != nil {
					t.Fatal(err)
				}
				delete(meta, "configurations")
				raw, _ = json.Marshal(meta)
				if err = os.WriteFile(filepath.Join(target, "snapshot.json"), raw, 0600); err != nil {
					t.Fatal(err)
				}
			case "wrong-version", "duplicate-record":
				raw, e := os.ReadFile(filepath.Join(target, "snapshot.json"))
				if e != nil {
					t.Fatal(e)
				}
				var meta map[string]any
				if e = json.Unmarshal(raw, &meta); e != nil {
					t.Fatal(e)
				}
				if kind == "wrong-version" {
					meta["version"] = "9.0.0"
				} else {
					records := meta["records"].([]any)
					records[1] = records[0]
					meta["records"] = records
				}
				raw, _ = json.Marshal(meta)
				if e = os.WriteFile(filepath.Join(target, "snapshot.json"), raw, 0600); e != nil {
					t.Fatal(e)
				}
			case "missing-target":
				if err = os.RemoveAll(target); err != nil {
					t.Fatal(err)
				}
			}
			mutateSnapshotFixture(t, s, store)
			downgrade, callbackErr := callback(context.Background(), "fixture", "2.0.0", "1.0.0", "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb")
			if callbackErr != nil {
				t.Fatal(callbackErr)
			}
			if err = downgrade.Activate(); err == nil {
				t.Fatal("incomplete data downgrade accepted")
			}
			if err = downgrade.Rollback(); err != nil {
				t.Fatal(err)
			}
			assertSnapshotState(t, s, store, false)
		})
	}
}
func TestSnapshotCopyRejectsSymlinksAndCancellation(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "source")
	if err := os.MkdirAll(source, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "world"), []byte("data"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := copySnapshotTree(ctx, source, filepath.Join(root, "canceled")); err == nil {
		t.Fatal("canceled capture accepted")
	}
	if err := os.Symlink(filepath.Join(source, "world"), filepath.Join(source, "link")); err != nil {
		t.Skip("symlinks unavailable")
	}
	if err := copySnapshotTree(context.Background(), source, filepath.Join(root, "linked")); err == nil {
		t.Fatal("symlink followed")
	}
}

func TestInterruptedSnapshotRecoveryRestoresDataAfterArchiveCommit(t *testing.T) {
	root, supervisor, store := snapshotFixture(t)
	transactionID := "cccccccccccccccccccccccccccccccc"
	snapshot, err := snapshotCallback(root, supervisor, store)(context.Background(), "fixture", "1.0.0", "2.0.0", transactionID)
	if err != nil {
		t.Fatal(err)
	}
	if err = snapshot.Commit(); err != nil {
		t.Fatal(err)
	}
	mutateSnapshotFixture(t, supervisor, store)
	ref := plugins.ActivationSnapshotRef{ID: transactionID, PluginID: "fixture", FromVersion: "1.0.0", ToVersion: "2.0.0"}
	if err = snapshotRecovery(root, supervisor, store)(context.Background(), ref, false); err != nil {
		t.Fatal(err)
	}
	assertSnapshotState(t, supervisor, store, true)
	if _, err = os.Stat(filepath.Join(root, "plugin-data-snapshots", "fixture", "1.0.0")); !os.IsNotExist(err) {
		t.Fatal("rolled-back snapshot remains published")
	}
}

func TestCommittedSnapshotRecoveryFinalizesIdempotently(t *testing.T) {
	root, supervisor, store := snapshotFixture(t)
	transactionID := "dddddddddddddddddddddddddddddddd"
	snapshot, err := snapshotCallback(root, supervisor, store)(context.Background(), "fixture", "1.0.0", "2.0.0", transactionID)
	if err != nil {
		t.Fatal(err)
	}
	if err = snapshot.Commit(); err != nil {
		t.Fatal(err)
	}
	ref := plugins.ActivationSnapshotRef{ID: transactionID, PluginID: "fixture", FromVersion: "1.0.0", ToVersion: "2.0.0"}
	recoverSnapshot := snapshotRecovery(root, supervisor, store)
	if err = recoverSnapshot(context.Background(), ref, true); err != nil {
		t.Fatal(err)
	}
	if err = recoverSnapshot(context.Background(), ref, true); err != nil {
		t.Fatalf("recovery was not idempotent: %v", err)
	}
	if !snapshotPathHasID(filepath.Join(root, "plugin-data-snapshots", "fixture", "1.0.0"), transactionID) {
		t.Fatal("committed data snapshot was not retained")
	}
}

func TestSnapshotRecoveryRepairsInterruptedMultiInstanceDirectorySwap(t *testing.T) {
	root, supervisor, store := snapshotFixture(t)
	callback := snapshotCallback(root, supervisor, store)
	base, err := callback(context.Background(), "fixture", "1.0.0", "2.0.0", "eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee")
	if err != nil {
		t.Fatal(err)
	}
	if err = base.Commit(); err != nil {
		t.Fatal(err)
	}
	if err = base.Finalize(); err != nil {
		t.Fatal(err)
	}
	mutateSnapshotFixture(t, supervisor, store)
	transactionID := "ffffffffffffffffffffffffffffffff"
	_, err = callback(context.Background(), "fixture", "2.0.0", "1.0.0", transactionID)
	if err != nil {
		t.Fatal(err)
	}
	// Simulate a crash after the first instance was moved aside and the second
	// instance's snapshot directory was already published.
	records, err := store.ServersForPlugin("fixture")
	if err != nil {
		t.Fatal(err)
	}
	for i, record := range records {
		destination := supervisor.Context(&record).Directory
		stage := snapshotRestorePath(destination, transactionID, record.ID)
		if i == 1 {
			if err = os.Mkdir(stage, 0700); err != nil {
				t.Fatal(err)
			}
			if err = copySnapshotTree(context.Background(), filepath.Join(root, "plugin-data-snapshots", "fixture", "1.0.0", record.ID), stage); err != nil {
				t.Fatal(err)
			}
		}
		if err = os.Rename(destination, stage+".old"); err != nil {
			t.Fatal(err)
		}
		if i == 1 {
			if err = os.Rename(stage, destination); err != nil {
				t.Fatal(err)
			}
		}
	}
	ref := plugins.ActivationSnapshotRef{ID: transactionID, PluginID: "fixture", FromVersion: "2.0.0", ToVersion: "1.0.0"}
	if err = snapshotRecovery(root, supervisor, store)(context.Background(), ref, false); err != nil {
		t.Fatal(err)
	}
	assertSnapshotState(t, supervisor, store, false)
	if _, err = os.Stat(filepath.Join(supervisor.Context(&records[0]).Directory, "world.dat")); err != nil {
		t.Fatal("interrupted restore did not repair the missing instance directory")
	}
	if _, err = os.Stat(filepath.Join(supervisor.Context(&records[1]).Directory, "world.dat")); err != nil {
		t.Fatal("interrupted restore did not repair the published instance directory")
	}
}
