package plugins

import (
	"context"
	"errors"
)

// RetryDeferred replays only a previously chosen package version, not interrupted game operations.
// The update path rechecks server/operation guards under the same plugin lease.
func (m *Manager) RetryDeferred(ctx context.Context) error {
	var failures []error
	for _, record := range m.List() {
		if record.DeferredVersion == "" || record.Source == "" {
			continue
		}
		if _, err := m.Update(ctx, record.Manifest.ID, record.DeferredVersion); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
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
