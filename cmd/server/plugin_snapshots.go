package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"naviserver/internal/domain"
	"naviserver/internal/plugins"
	"naviserver/internal/runner"
	"naviserver/internal/storage"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	sdk "github.com/andre-carbajal/NaviServer/plugin-sdk"
)

var snapshotPluginID = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,127}$`)

type pluginDataSnapshot struct {
	SchemaVersion  int               `json:"schemaVersion"`
	TransactionID  string            `json:"transactionId,omitempty"`
	PluginID       string            `json:"pluginId,omitempty"`
	JavaVersions   []int             `json:"javaVersions"`
	Version        string            `json:"version"`
	TargetVersion  string            `json:"targetVersion,omitempty"`
	Records        []domain.Server   `json:"records"`
	Configurations []json.RawMessage `json:"configurations"`
	Consents       []json.RawMessage `json:"consents"`
}

type pluginSnapshotRestoreEntry struct {
	destination, stage, old string
	moved, published        bool
}

func copySnapshotTree(ctx context.Context, source, destination string) error {
	return filepath.Walk(source, func(filename string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		relative, err := filepath.Rel(source, filename)
		if err != nil {
			return err
		}
		target := filepath.Join(destination, relative)
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("snapshot does not follow symlinks")
		}
		if info.IsDir() {
			return os.MkdirAll(target, info.Mode().Perm())
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("snapshot contains special file")
		}
		input, err := os.Open(filename)
		if err != nil {
			return err
		}
		output, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, info.Mode().Perm())
		if err != nil {
			_ = input.Close()
			return err
		}
		_, copyErr := io.Copy(output, input)
		return errors.Join(copyErr, input.Close(), output.Close())
	})
}
func snapshotCallback(root string, supervisor *runner.Supervisor, store *storage.GormStore) func(context.Context, string, string, string, string) (*plugins.ActivationSnapshot, error) {
	return func(ctx context.Context, id, from, to, transactionID string) (*plugins.ActivationSnapshot, error) {
		if !snapshotPluginID.MatchString(id) || !sdk.VersionMatches(from, "*") || !sdk.VersionMatches(to, "*") {
			return nil, errors.New("invalid plugin snapshot identity")
		}
		records, err := store.ServersForPlugin(id)
		if err != nil {
			return nil, err
		}
		for _, record := range records {
			if record.Status != "STOPPED" || supervisor.IsRunning(record.ID) {
				return nil, fmt.Errorf("snapshot requires stopped servers")
			}
		}
		directory := filepath.Join(root, "plugin-data-snapshots", id)
		if err = os.MkdirAll(directory, 0700); err != nil {
			return nil, err
		}
		if !validSnapshotTransactionID(transactionID) {
			return nil, errors.New("invalid snapshot transaction ID")
		}
		capture := filepath.Join(directory, ".activation-"+transactionID)
		if err = os.Mkdir(capture, 0700); err != nil {
			return nil, err
		}
		metadata := pluginDataSnapshot{SchemaVersion: 1, TransactionID: transactionID, PluginID: id, Version: from, TargetVersion: to, Records: records}
		for i := range records {
			record := records[i]
			metadata.JavaVersions = append(metadata.JavaVersions, record.JavaVersion)
			metadata.Configurations = append(metadata.Configurations, record.Configuration)
			metadata.Consents = append(metadata.Consents, record.Consent)
			if err = copySnapshotTree(ctx, supervisor.Context(&record).Directory, filepath.Join(capture, record.ID)); err != nil {
				_ = os.RemoveAll(capture)
				return nil, err
			}
		}
		encoded, err := json.Marshal(metadata)
		if err == nil {
			err = os.WriteFile(filepath.Join(capture, "snapshot.json"), encoded, 0600)
		}
		if err != nil {
			_ = os.RemoveAll(capture)
			return nil, err
		}
		// A downgrade requires the target-version consistent data snapshot, not merely
		// an older executable. Defer publishing it until the package transaction is journaled.
		downgrade := sdk.VersionMatches(strings.TrimPrefix(from, "v"), ">"+strings.TrimPrefix(to, "v"))
		activate := func() error {
			if !downgrade {
				return nil
			}
			return restorePluginSnapshot(supervisor, store, id, filepath.Join(directory, strings.TrimPrefix(to, "v")), to, transactionID)
		}
		commit := func() error { return commitPluginSnapshot(directory, capture, from, transactionID) }
		rollback := func() error {
			return rollbackPluginSnapshot(directory, capture, from, transactionID, func(source string) error {
				return restorePluginSnapshot(supervisor, store, id, source, from, transactionID)
			})
		}
		finalize := func() error { return finalizePluginSnapshot(directory, capture, from, transactionID) }
		return &plugins.ActivationSnapshot{ID: transactionID, Activate: activate, Commit: commit, Rollback: rollback, Finalize: finalize}, nil
	}
}

func snapshotRecovery(root string, supervisor *runner.Supervisor, store *storage.GormStore) func(context.Context, plugins.ActivationSnapshotRef, bool) error {
	return func(ctx context.Context, ref plugins.ActivationSnapshotRef, committed bool) error {
		if !validSnapshotTransactionID(ref.ID) || !snapshotPluginID.MatchString(ref.PluginID) || !sdk.VersionMatches(ref.FromVersion, "*") || !sdk.VersionMatches(ref.ToVersion, "*") {
			return errors.New("invalid plugin snapshot recovery reference")
		}
		directory := filepath.Join(root, "plugin-data-snapshots", ref.PluginID)
		capture := filepath.Join(directory, ".activation-"+ref.ID)
		restore := func(source string) error {
			return restorePluginSnapshot(supervisor, store, ref.PluginID, source, ref.FromVersion, ref.ID)
		}
		if committed {
			return finalizePluginSnapshot(directory, capture, ref.FromVersion, ref.ID)
		}
		return rollbackPluginSnapshot(directory, capture, ref.FromVersion, ref.ID, restore)
	}
}

func validSnapshotTransactionID(id string) bool {
	if len(id) != 32 {
		return false
	}
	_, err := hex.DecodeString(id)
	return err == nil
}

func readPluginSnapshot(path string) (pluginDataSnapshot, error) {
	var saved pluginDataSnapshot
	info, err := os.Lstat(path)
	if err != nil {
		return saved, err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return saved, errors.New("plugin snapshot path is not a directory")
	}
	metadata := filepath.Join(path, "snapshot.json")
	info, err = os.Lstat(metadata)
	if err != nil {
		return saved, err
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return saved, errors.New("plugin snapshot metadata is not a regular file")
	}
	encoded, err := os.ReadFile(metadata)
	if err != nil {
		return saved, err
	}
	if err = json.Unmarshal(encoded, &saved); err != nil {
		return saved, err
	}
	return saved, nil
}

func snapshotPathHasID(path, id string) bool {
	saved, err := readPluginSnapshot(path)
	return err == nil && saved.TransactionID == id
}

func commitPluginSnapshot(directory, capture, from, transactionID string) error {
	archive := filepath.Join(directory, strings.TrimPrefix(from, "v"))
	previous := filepath.Join(directory, ".previous-"+transactionID)
	if snapshotPathHasID(archive, transactionID) {
		return nil
	}
	info, err := os.Lstat(capture)
	if err != nil {
		return fmt.Errorf("activation snapshot capture is unavailable: %w", err)
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 || !snapshotPathHasID(capture, transactionID) {
		return errors.New("activation snapshot capture is incomplete")
	}
	if _, err := os.Lstat(archive); err == nil {
		if _, previousErr := os.Lstat(previous); previousErr == nil {
			return errors.New("previous plugin snapshot already staged")
		}
		if err = os.Rename(archive, previous); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := os.Rename(capture, archive); err != nil {
		if _, previousErr := os.Lstat(previous); previousErr == nil {
			return errors.Join(err, os.Rename(previous, archive))
		}
		return err
	}
	return nil
}

func rollbackPluginSnapshot(directory, capture, from, transactionID string, restore func(string) error) error {
	archive := filepath.Join(directory, strings.TrimPrefix(from, "v"))
	previous := filepath.Join(directory, ".previous-"+transactionID)
	source := ""
	if snapshotPathHasID(archive, transactionID) {
		source = archive
	} else if _, err := os.Lstat(capture); err == nil {
		if saved, readErr := readPluginSnapshot(capture); readErr == nil {
			if saved.TransactionID != transactionID || saved.Version != from {
				return errors.New("activation snapshot identity mismatch")
			}
			source = capture
		} else if !os.IsNotExist(readErr) {
			return readErr
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	if source != "" {
		if err := restore(source); err != nil {
			return err
		}
		if source == archive {
			if err := os.RemoveAll(archive); err != nil {
				return err
			}
		}
	}
	if err := os.RemoveAll(capture); err != nil {
		return err
	}
	if _, err := os.Lstat(previous); err == nil {
		_, archiveErr := os.Lstat(archive)
		if os.IsNotExist(archiveErr) {
			return os.Rename(previous, archive)
		}
		if archiveErr != nil {
			return archiveErr
		}
		return errors.New("cannot restore previous plugin snapshot over an existing version snapshot")
	} else if !os.IsNotExist(err) {
		return err
	}
	return nil
}

func finalizePluginSnapshot(directory, capture, from, transactionID string) error {
	archive := filepath.Join(directory, strings.TrimPrefix(from, "v"))
	if !snapshotPathHasID(archive, transactionID) {
		if err := commitPluginSnapshot(directory, capture, from, transactionID); err != nil {
			return err
		}
	}
	if !snapshotPathHasID(archive, transactionID) {
		return errors.New("committed plugin snapshot is unavailable")
	}
	if err := os.RemoveAll(filepath.Join(directory, ".previous-"+transactionID)); err != nil {
		return err
	}
	return os.RemoveAll(capture)
}

func snapshotRestorePath(destination, transactionID, serverID string) string {
	identity := sha256.Sum256([]byte(serverID))
	name := ".snapshot-restore-" + transactionID + "-" + hex.EncodeToString(identity[:8])
	return filepath.Join(filepath.Dir(destination), name)
}

func recoverIncompletePluginRestore(entries []pluginSnapshotRestoreEntry) error {
	for _, item := range entries {
		oldInfo, oldErr := os.Lstat(item.old)
		stageInfo, stageErr := os.Lstat(item.stage)
		destinationInfo, destinationErr := os.Lstat(item.destination)
		if oldErr == nil {
			info := oldInfo
			if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
				return errors.New("interrupted plugin data backup is not a directory")
			}
			if destinationErr == nil {
				if err := os.RemoveAll(item.destination); err != nil {
					return err
				}
			} else if !os.IsNotExist(destinationErr) {
				return destinationErr
			}
			if err := os.Rename(item.old, item.destination); err != nil {
				return fmt.Errorf("recover interrupted plugin data restore: %w", err)
			}
		} else if !os.IsNotExist(oldErr) {
			return oldErr
		} else if stageErr == nil && destinationErr != nil {
			if !os.IsNotExist(destinationErr) {
				return destinationErr
			}
			return errors.New("plugin data destination missing during snapshot recovery")
		} else if stageErr != nil && !os.IsNotExist(stageErr) {
			return stageErr
		} else if destinationErr != nil && !os.IsNotExist(destinationErr) {
			return destinationErr
		} else if destinationInfo == nil {
			return errors.New("plugin data destination missing during snapshot recovery")
		}
		if stageErr != nil && !os.IsNotExist(stageErr) {
			return stageErr
		}
		if stageInfo != nil {
			if err := os.RemoveAll(item.stage); err != nil {
				return err
			}
		}
	}
	return nil
}

func restorePluginSnapshot(supervisor *runner.Supervisor, store *storage.GormStore, id, snapshot, expectedVersion, transactionID string) error {
	if !validSnapshotTransactionID(transactionID) || !snapshotPluginID.MatchString(id) || !sdk.VersionMatches(expectedVersion, "*") {
		return errors.New("invalid plugin data restore transaction ID")
	}
	saved, err := readPluginSnapshot(snapshot)
	if err != nil {
		return err
	}
	if saved.SchemaVersion != 1 || saved.Version != expectedVersion || (saved.PluginID != "" && saved.PluginID != id) || len(saved.Records) != len(saved.Configurations) || len(saved.Records) != len(saved.Consents) || len(saved.Records) != len(saved.JavaVersions) {
		return fmt.Errorf("snapshot metadata is incomplete or incompatible")
	}
	current, err := store.ServersForPlugin(id)
	if err != nil {
		return err
	}
	byID := map[string]domain.Server{}
	for _, record := range current {
		byID[record.ID] = record
	}
	if len(current) != len(saved.Records) {
		return fmt.Errorf("snapshot associations changed; explicit migration required")
	}
	entries := make([]pluginSnapshotRestoreEntry, 0, len(saved.Records))
	seen := map[string]bool{}
	destinations := map[string]bool{}
	defer func() {
		for _, item := range entries {
			_ = os.RemoveAll(item.stage)
		}
	}()
	// Validate every instance before changing ANY original data.
	for i := range saved.Records {
		record := &saved.Records[i]
		live, exists := byID[record.ID]
		if !exists || seen[record.ID] || record.PluginID != id || record.TypeID != live.TypeID || record.FolderName != live.FolderName || record.Status != "STOPPED" {
			return fmt.Errorf("snapshot association is incompatible")
		}
		seen[record.ID] = true
		record.Configuration = saved.Configurations[i]
		record.Consent = saved.Consents[i]
		record.JavaVersion = saved.JavaVersions[i]
		if (len(record.Configuration) > 0 && !json.Valid(record.Configuration)) || (len(record.Consent) > 0 && !json.Valid(record.Consent)) {
			return fmt.Errorf("snapshot JSON is invalid")
		}
		source := filepath.Join(snapshot, record.ID)
		info, err := os.Lstat(source)
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("snapshot instance data is missing")
		}
		destination := supervisor.Context(record).Directory
		if destinations[filepath.Clean(destination)] {
			return errors.New("snapshot instances share a data directory")
		}
		destinations[filepath.Clean(destination)] = true
		rootAbs, rootErr := filepath.EvalSymlinks(supervisor.ServersPath)
		parentAbs, parentErr := filepath.EvalSymlinks(filepath.Dir(destination))
		relative, relErr := filepath.Rel(rootAbs, parentAbs)
		if rootErr != nil || parentErr != nil || relErr != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(os.PathSeparator)) {
			return fmt.Errorf("snapshot directory escapes server root")
		}
		stage := snapshotRestorePath(destination, transactionID, record.ID)
		entries = append(entries, pluginSnapshotRestoreEntry{destination: destination, stage: stage, old: stage + ".old"})
	}
	if err = recoverIncompletePluginRestore(entries); err != nil {
		return err
	}
	for i := range entries {
		item := &entries[i]
		recordDirectory := filepath.Join(snapshot, saved.Records[i].ID)
		if err = os.Mkdir(item.stage, 0700); err != nil {
			return err
		}
		if err = copySnapshotTree(context.Background(), recordDirectory, item.stage); err != nil {
			return err
		}
	}
	rollbackFiles := func() error {
		var failures []error
		for i := len(entries) - 1; i >= 0; i-- {
			item := &entries[i]
			if item.published {
				if err := os.RemoveAll(item.destination); err != nil {
					failures = append(failures, err)
				}
			}
			if item.moved {
				if err := os.Rename(item.old, item.destination); err != nil {
					failures = append(failures, fmt.Errorf("original retained at %s: %w", item.old, err))
				}
			}
		}
		return errors.Join(failures...)
	}
	for i := range entries {
		item := &entries[i]
		if err = os.Rename(item.destination, item.old); err != nil {
			return errors.Join(err, rollbackFiles())
		}
		item.moved = true
		if err = os.Rename(item.stage, item.destination); err != nil {
			return errors.Join(err, rollbackFiles())
		}
		item.published = true
	}
	if err = store.RestorePluginSnapshots(id, saved.Records); err != nil {
		return errors.Join(err, rollbackFiles())
	}
	var cleanup []error
	for _, item := range entries {
		cleanup = append(cleanup, os.RemoveAll(item.old))
	}
	return errors.Join(cleanup...)
}
