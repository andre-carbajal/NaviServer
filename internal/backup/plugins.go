package backup

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"naviserver/internal/domain"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

type BackupSelection struct {
	Includes, Excludes []string
	Before, After      func(context.Context) error
}

func (s BackupSelection) Contains(name string) bool {
	match := func(pattern string) bool {
		if pattern == "**" || pattern == "." {
			return true
		}
		if before, ok := strings.CutSuffix(pattern, "/**"); ok {
			prefix := before
			return name == prefix || strings.HasPrefix(name, prefix+"/")
		}
		ok, _ := path.Match(pattern, name)
		return ok || name == pattern || strings.HasPrefix(name, strings.TrimSuffix(pattern, "/")+"/")
	}
	if slices.ContainsFunc(s.Excludes, match) {
		return false
	}
	if len(s.Includes) == 0 {
		return true
	}
	return slices.ContainsFunc(s.Includes, match)
}
func ValidateSelection(selection BackupSelection) error {
	for _, pattern := range append(append([]string{}, selection.Includes...), selection.Excludes...) {
		if pattern == "" || path.IsAbs(pattern) || strings.ContainsAny(pattern, "\\:") {
			return fmt.Errorf("backup patterns must be relative")
		}
		if slices.Contains(strings.Split(pattern, "/"), "..") {
			return fmt.Errorf("backup traversal is forbidden")
		}
		if _, err := path.Match(pattern, "test"); err != nil {
			return err
		}
	}
	return nil
}
func (m *Manager) StoppedLease(id string) (func(), error) {
	if m == nil || m.Store == nil {
		return nil, errors.New("server assignment state is unavailable")
	}
	if m.AcquireStopped != nil {
		return m.AcquireStopped(id)
	}
	lock, _ := m.instanceLocks.LoadOrStore(id, &sync.Mutex{})
	mutex := lock.(*sync.Mutex)
	mutex.Lock()
	srv, err := m.Store.GetServerByID(id)
	if err != nil {
		mutex.Unlock()
		return nil, err
	}
	if srv == nil || srv.Status != "STOPPED" {
		mutex.Unlock()
		return nil, fmt.Errorf("server must be STOPPED with no live process")
	}
	return mutex.Unlock, nil
}

// AcquireBackupLease serializes concurrent backups for the same server.
// When the server is STOPPED and AcquireStopped is configured, it acquires the
// full stopped lease so neither server starts nor plugin updates can cross a
// stopped backup. When the server is RUNNING, it acquires the per-server backup
// lock (and plugin lease if configured) to allow online/hot backups.
func (m *Manager) AcquireBackupLease(id string) (func(), error) {
	if m == nil || m.Store == nil {
		return nil, errors.New("server assignment state is unavailable")
	}
	srv, err := m.Store.GetServerByID(id)
	if err != nil {
		return nil, err
	}
	if srv == nil {
		return nil, fmt.Errorf("server with ID '%s' not found in database", id)
	}
	if !m.isOnlineServer(srv) && m.AcquireStopped != nil {
		release, stopErr := m.AcquireStopped(id)
		if stopErr == nil {
			lock, _ := m.instanceLocks.LoadOrStore(id, &sync.Mutex{})
			mutex := lock.(*sync.Mutex)
			mutex.Lock()
			return func() {
				mutex.Unlock()
				release()
			}, nil
		}
		// Re-check whether the server transitioned to RUNNING concurrently.
		srv, err = m.Store.GetServerByID(id)
		if err != nil {
			return nil, err
		}
		if srv == nil || !m.isOnlineServer(srv) {
			return nil, stopErr
		}
	}
	releasePlugin := func() {}
	if m.AcquirePlugin != nil && srv.PluginID != "" {
		releasePlugin = m.AcquirePlugin(srv.PluginID)
	}
	lock, _ := m.instanceLocks.LoadOrStore(id, &sync.Mutex{})
	mutex := lock.(*sync.Mutex)
	mutex.Lock()
	srv, err = m.Store.GetServerByID(id)
	if err != nil {
		mutex.Unlock()
		releasePlugin()
		return nil, err
	}
	if srv == nil {
		mutex.Unlock()
		releasePlugin()
		return nil, fmt.Errorf("server with ID '%s' not found in database", id)
	}
	return func() {
		mutex.Unlock()
		releasePlugin()
	}, nil
}

const backupMetadataName = ".naviserver-backup.json"

type archiveMetadata struct {
	HasMetadata   bool            `json:"-"`
	Includes      []string        `json:"includes,omitempty"`
	Excludes      []string        `json:"excludes,omitempty"`
	SchemaVersion int             `json:"schemaVersion"`
	PluginID      string          `json:"pluginId"`
	TypeID        string          `json:"typeId"`
	Configuration json.RawMessage `json:"configuration,omitempty"`
	Version       string          `json:"version,omitempty"`
	Loader        string          `json:"loader,omitempty"`
	JavaVersion   int             `json:"javaVersion,omitempty"`
	RAM           int             `json:"ram,omitempty"`
	Port          int             `json:"port,omitempty"`
	CustomArgs    string          `json:"customArgs,omitempty"`
}
type RestoreMetadata = archiveMetadata

func metadataFor(server *domain.Server) archiveMetadata {
	plugin, typeID := server.PluginID, server.TypeID
	if plugin == "" {
		plugin = "minecraft-java"
		typeID = "minecraft-java"
	}
	return archiveMetadata{SchemaVersion: 1, PluginID: plugin, TypeID: typeID, Configuration: server.Configuration, Version: server.Version, Port: server.Port}
}
func readArchiveMetadata(stage string) (archiveMetadata, error) {
	var meta archiveMetadata
	filename := filepath.Join(stage, backupMetadataName)
	raw, err := os.ReadFile(filename)
	if os.IsNotExist(err) {
		return archiveMetadata{SchemaVersion: 1, PluginID: "minecraft-java", TypeID: "minecraft-java"}, nil
	}
	if err != nil {
		return meta, err
	}
	if err = json.Unmarshal(raw, &meta); err != nil {
		return meta, fmt.Errorf("invalid backup metadata: %w", err)
	}
	meta.HasMetadata = true
	if meta.SchemaVersion != 1 || meta.PluginID == "" || meta.TypeID == "" {
		return meta, fmt.Errorf("unsupported backup metadata")
	}
	if err = ValidateSelection(BackupSelection{Includes: meta.Includes, Excludes: meta.Excludes}); err != nil {
		return meta, err
	}
	if err = os.Remove(filename); err != nil {
		return meta, err
	}
	return meta, nil
}

func preserveUnselected(source, stage string, selection BackupSelection) error {
	if err := ValidateSelection(selection); err != nil {
		return err
	}
	return filepath.Walk(source, func(filename string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(source, filename)
		if err != nil {
			return err
		}
		if relative == "." || info.IsDir() || info.Mode()&os.ModeSymlink != 0 || selection.Contains(filepath.ToSlash(relative)) {
			return nil
		}
		destination := filepath.Join(stage, relative)
		if _, err = os.Stat(destination); err == nil {
			return nil
		}
		if err = os.MkdirAll(filepath.Dir(destination), 0755); err != nil {
			return err
		}
		input, err := os.Open(filename)
		if err != nil {
			return err
		}
		output, err := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, info.Mode().Perm())
		if err != nil {
			_ = input.Close()
			return err
		}
		_, copyErr := io.Copy(output, input)
		return errors.Join(copyErr, input.Close(), output.Close())
	})
}
func PreserveRuntime(source, stage string, metadata RestoreMetadata) error {
	return preserveUnselected(source, stage, BackupSelection{Includes: metadata.Includes, Excludes: metadata.Excludes})
}
