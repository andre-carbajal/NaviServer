package plugins

import (
	"encoding/json"
	"fmt"
	"path/filepath"
)

type InventoryStore interface {
	LoadPluginInventory() ([]byte, error)
	SavePluginInventory([]byte) error
}

// UseInventoryStore binds the production durable inventory. A legacy local JSON
// inventory is imported only when SQLite has no record; credentials stay separate.
func (m *Manager) UseInventoryStore(store InventoryStore) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	payload, err := store.LoadPluginInventory()
	if err != nil {
		return err
	}
	if len(payload) > 0 {
		next := inventory{}
		if err = json.Unmarshal(payload, &next); err != nil {
			return fmt.Errorf("invalid persistent plugin inventory: %w", err)
		}
		if next.Records == nil {
			next.Records = map[string]Record{}
		}
		if next.Removed == nil {
			next.Removed = map[string]bool{}
		}
		for _, host := range m.hosts {
			_ = host.Close()
		}
		m.state = next
		m.hosts = map[string]*Host{}
		for id, record := range next.Records {
			if record.Directory == "" {
				record.Directory = filepath.Join(m.root, "packages", id, record.Version)
			}
			m.state.Records[id] = record
			m.hosts[id] = NewHost(record.Manifest, record.Directory)
		}
	} else {
		payload, err = json.Marshal(m.state)
		if err != nil {
			return err
		}
		if err = store.SavePluginInventory(payload); err != nil {
			return err
		}
	}
	m.InventoryStore = store
	return nil
}
