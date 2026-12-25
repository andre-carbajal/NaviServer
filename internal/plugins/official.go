package plugins

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"runtime"
)

//go:embed official_plugins.json
var officialPluginsJSON []byte

type OfficialPluginPlatform struct {
	OS   string `json:"os"`
	Arch string `json:"arch"`
}

type OfficialPlugin struct {
	ID          string                   `json:"id"`
	Name        string                   `json:"name"`
	Description string                   `json:"description"`
	Repository  string                   `json:"repository"`
	Seed        bool                     `json:"seed"`
	SeedVersion string                   `json:"seedVersion,omitempty"`
	Required    bool                     `json:"required"`
	Platforms   []OfficialPluginPlatform `json:"platforms"`
}

type OfficialPluginStatus struct {
	OfficialPlugin
	Compatible       bool   `json:"compatible"`
	Installed        bool   `json:"installed"`
	InstalledVersion string `json:"installedVersion,omitempty"`
}

var officialPlugins []OfficialPlugin

func init() {
	if err := json.Unmarshal(officialPluginsJSON, &officialPlugins); err != nil {
		panic(fmt.Sprintf("parse embedded official_plugins.json: %v", err))
	}
}

// OfficialPlugins returns a copy of the embedded official plugin catalog.
func OfficialPlugins() []OfficialPlugin {
	out := make([]OfficialPlugin, len(officialPlugins))
	for i, p := range officialPlugins {
		p.Platforms = append([]OfficialPluginPlatform(nil), p.Platforms...)
		out[i] = p
	}
	return out
}

// OfficialPluginByID returns the official plugin entry matching id, if present.
func OfficialPluginByID(id string) (OfficialPlugin, bool) {
	for _, p := range officialPlugins {
		if p.ID == id {
			p.Platforms = append([]OfficialPluginPlatform(nil), p.Platforms...)
			return p, true
		}
	}
	return OfficialPlugin{}, false
}

// IsPlatformCompatible reports whether this official plugin supports the given OS and architecture.
func (p OfficialPlugin) IsPlatformCompatible(goos, goarch string) bool {
	if len(p.Platforms) == 0 {
		return true
	}
	for _, plat := range p.Platforms {
		if plat.OS == goos && plat.Arch == goarch {
			return true
		}
	}
	return false
}

// OfficialCatalog returns the official plugin catalog annotated with host compatibility
// and current installation state.
func (m *Manager) OfficialCatalog() []OfficialPluginStatus {
	return m.officialCatalogForPlatform(runtime.GOOS, runtime.GOARCH)
}

func (m *Manager) officialCatalogForPlatform(goos, goarch string) []OfficialPluginStatus {
	catalog := OfficialPlugins()
	m.mu.Lock()
	defer m.mu.Unlock()
	statuses := make([]OfficialPluginStatus, 0, len(catalog))
	for _, p := range catalog {
		status := OfficialPluginStatus{
			OfficialPlugin: p,
			Compatible:     p.IsPlatformCompatible(goos, goarch),
		}
		if rec, ok := m.state.Records[p.ID]; ok {
			status.Installed = true
			status.InstalledVersion = rec.Version
		}
		statuses = append(statuses, status)
	}
	return statuses
}
