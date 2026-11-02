package plugins

import (
	"errors"
	sdk "github.com/andre-carbajal/NaviServer/plugin-sdk"
	"path/filepath"
	"runtime"
	"testing"
)

func builtinRefreshManifest() sdk.Manifest {
	return sdk.Manifest{SchemaVersion: 1, ProtocolMajor: 1, ID: "builtin", Name: "Builtin", Version: "1.0.0", NaviServerRange: "*", EntryPoint: "plugin", Platforms: []sdk.Platform{{OS: runtime.GOOS, Arch: runtime.GOARCH}}, Types: []sdk.ServerType{{ID: "game", Name: "Game", Configuration: sdk.Schema{Type: "object"}}}}
}
func TestBuiltinDeclarationRefreshPreservesPolicyAndScopes(t *testing.T) {
	for _, tc := range []string{"refresh", "blocked", "github", "different-directory", "different-version", "removed"} {
		t.Run(tc, func(t *testing.T) {
			m, err := NewManager(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			manifest := builtinRefreshManifest()
			dir := filepath.Join(t.TempDir(), "package")
			if err = m.RegisterBuiltin(manifest, dir); err != nil {
				t.Fatal(err)
			}
			old, _ := m.Get(manifest.ID)
			defer old.Close()
			m.mu.Lock()
			r := m.state.Records[manifest.ID]
			r.UpdatePolicy.Automatic = true
			r.UpdatePolicy.IntervalHours = 48
			if tc == "github" {
				r.Source = "https://github.com/owner/plugin"
			}
			m.state.Records[manifest.ID] = r
			if tc == "removed" {
				m.state.Removed[manifest.ID] = true
			}
			m.mu.Unlock()
			calls := 0
			m.CanUpdate = func(string) error {
				calls++
				_ = m.List()
				if tc == "blocked" {
					return errors.New("running")
				}
				return nil
			}
			configured := 0
			m.ConfigureHost = func(*Host) { configured++ }
			manifest.Name = "Updated"
			if tc == "different-directory" {
				dir = filepath.Join(t.TempDir(), "other")
			}
			if tc == "different-version" {
				manifest.Version = "2.0.0"
			}
			err = m.RegisterBuiltin(manifest, dir)
			if tc == "blocked" && err == nil {
				t.Fatal("running refresh allowed")
			}
			if tc != "blocked" && err != nil {
				t.Fatal(err)
			}
			current, _ := m.Get("builtin")
			defer current.Close()
			record := m.List()[0]
			if tc == "refresh" {
				if current == old || record.Manifest.Name != "Updated" || calls != 1 || configured != 1 {
					t.Fatal("refresh not applied")
				}
			} else if current != old || record.Manifest.Name != "Builtin" {
				t.Fatal("unrelated record overwritten")
			}
			if !record.UpdatePolicy.Automatic || record.UpdatePolicy.IntervalHours != 48 {
				t.Fatal("policy lost")
			}
		})
	}
}
func TestBuiltinRefreshInventoryFailurePreservesRecordHost(t *testing.T) {
	m, _ := NewManager(t.TempDir())
	manifest := builtinRefreshManifest()
	dir := t.TempDir()
	if err := m.RegisterBuiltin(manifest, dir); err != nil {
		t.Fatal(err)
	}
	old, _ := m.Get("builtin")
	defer old.Close()
	m.CanUpdate = func(string) error { return nil }
	m.InventoryStore = rejectInventory{}
	manifest.Name = "Changed"
	if err := m.RegisterBuiltin(manifest, dir); err == nil {
		t.Fatal("failed durability accepted")
	}
	current, _ := m.Get("builtin")
	if current != old || m.List()[0].Manifest.Name != "Builtin" {
		t.Fatal("failed refresh changed state")
	}
}

type rejectInventory struct{}

func (rejectInventory) LoadPluginInventory() ([]byte, error) { return nil, nil }
func (rejectInventory) SavePluginInventory([]byte) error     { return errors.New("disk unavailable") }
