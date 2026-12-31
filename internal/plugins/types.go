package plugins

import (
	"errors"
	"fmt"
	"sort"

	sdk "github.com/andre-carbajal/naviserver-plugin-sdk"
)

type TypeRegistration struct {
	PluginID        string               `json:"pluginId"`
	PluginVersion   string               `json:"pluginVersion,omitempty"`
	ProviderID      string               `json:"providerId,omitempty"`
	TypeID          string               `json:"typeId"`
	Name            string               `json:"name"`
	Icon            string               `json:"icon,omitempty"`
	IconFile        string               `json:"iconFile,omitempty"`
	Configuration   sdk.Schema           `json:"configuration"`
	Capabilities    sdk.Capabilities     `json:"capabilities"`
	PortAllocations []sdk.PortAllocation `json:"portAllocations"`
}

func (m *Manager) ServerTypes() ([]TypeRegistration, error) {
	m.mu.Lock()
	result := make([]TypeRegistration, 0)
	for _, record := range m.state.Records {
		for _, item := range record.Manifest.Types {
			icon := item.Icon
			if icon == "" {
				icon = record.Manifest.Icon
			}
			result = append(result, TypeRegistration{
				PluginID:        record.Manifest.ID,
				PluginVersion:   record.Manifest.Version,
				TypeID:          item.ID,
				Name:            item.Name,
				Icon:            icon,
				IconFile:        item.IconFile,
				Configuration:   item.Configuration,
				Capabilities:    item.Capabilities,
				PortAllocations: item.PortAllocations,
			})
		}
	}
	m.mu.Unlock()

	seen := map[string]string{}
	for _, item := range result {
		if owner, ok := seen[item.TypeID]; ok && owner != item.PluginID {
			return nil, fmt.Errorf("server type ID %q has multiple owners", item.TypeID)
		}
		seen[item.TypeID] = item.PluginID
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].PluginID == result[j].PluginID {
			return result[i].TypeID < result[j].TypeID
		}
		return result[i].PluginID < result[j].PluginID
	})
	return result, nil
}

func (m *Manager) validateManifestTypeIDs(manifest sdk.Manifest) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for owner, record := range m.state.Records {
		if owner == manifest.ID {
			continue
		}
		for _, current := range record.Manifest.Types {
			for _, candidate := range manifest.Types {
				if current.ID == candidate.ID {
					return fmt.Errorf("server type ID %q is already owned by plugin %q", candidate.ID, owner)
				}
			}
		}
	}
	return nil
}

func (m *Manager) ResolveType(pluginID, typeID string) (sdk.ServerType, error) {
	host, err := m.Get(pluginID)
	if err != nil {
		return sdk.ServerType{}, err
	}
	for _, item := range host.Manifest.Types {
		if item.ID == typeID {
			return item, nil
		}
	}
	return sdk.ServerType{}, errors.New("server type not found")
}
