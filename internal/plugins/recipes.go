package plugins

import (
	"errors"
	"fmt"
	gamerecipes "naviserver/internal/recipes"
	"slices"
	"sort"
	"strings"

	sdk "github.com/andre-carbajal/naviserver-plugin-sdk"
)

type TypeRegistration struct {
	PluginID        string               `json:"pluginId"`
	PluginVersion   string               `json:"pluginVersion,omitempty"`
	ProviderID      string               `json:"providerId,omitempty"`
	TypeID          string               `json:"typeId"`
	Name            string               `json:"name"`
	Icon            string               `json:"icon,omitempty"`
	Configuration   sdk.Schema           `json:"configuration"`
	Capabilities    sdk.Capabilities     `json:"capabilities"`
	PortAllocations []sdk.PortAllocation `json:"portAllocations"`
	Recipe          *gamerecipes.Ref     `json:"recipe,omitempty"`
}

type RecipeProvider struct {
	Record  Record
	Binding sdk.TypeBinding
}

// SetRecipeStore attaches immutable recipe revisions to the existing type registry.
func (m *Manager) SetRecipeStore(store *gamerecipes.Store) {
	m.typeMu.Lock()
	defer m.typeMu.Unlock()
	m.mu.Lock()
	m.recipeStore = store
	m.mu.Unlock()
}

func (m *Manager) ImportRecipe(raw []byte) (gamerecipes.Revision, error) {
	revision, err := gamerecipes.Parse(raw)
	if err != nil {
		return gamerecipes.Revision{}, err
	}
	m.typeMu.Lock()
	defer m.typeMu.Unlock()
	m.mu.Lock()
	store := m.recipeStore
	for owner, record := range m.state.Records {
		if owner == gamerecipes.ProviderID {
			m.mu.Unlock()
			return gamerecipes.Revision{}, errors.New("recipe provider ID is reserved")
		}
		for _, item := range record.Manifest.Types {
			if item.ID == revision.Document.TypeID() {
				m.mu.Unlock()
				return gamerecipes.Revision{}, fmt.Errorf("recipe type ID %q is already owned by plugin %q", item.ID, owner)
			}
		}
	}
	m.mu.Unlock()
	if store == nil {
		return gamerecipes.Revision{}, errors.New("recipe registry unavailable")
	}
	return store.Import(raw)
}

func (m *Manager) ServerTypes() ([]TypeRegistration, error) {
	m.mu.Lock()
	store := m.recipeStore
	result := make([]TypeRegistration, 0)
	for _, record := range m.state.Records {
		for _, item := range record.Manifest.Types {
			icon := item.Icon
			if icon == "" {
				icon = record.Manifest.Icon
			}
			result = append(result, TypeRegistration{PluginID: record.Manifest.ID, PluginVersion: record.Manifest.Version, TypeID: item.ID, Name: item.Name, Icon: icon, Configuration: item.Configuration, Capabilities: item.Capabilities, PortAllocations: item.PortAllocations})
		}
	}
	m.mu.Unlock()
	if store != nil {
		revisions, err := store.List()
		if err != nil {
			return nil, err
		}
		latest := map[string]gamerecipes.Revision{}
		for _, revision := range revisions {
			prior, ok := latest[revision.Document.ID]
			if !ok || compareRecipeVersions(revision.Document.Version, prior.Document.Version) > 0 {
				latest[revision.Document.ID] = revision
			}
		}
		for _, revision := range latest {
			item := revision.ServerType()
			provider := m.resolveRecipeProvider(revision)
			item.Capabilities = recipeCapabilities(revision.Document.Capabilities, provider)
			registration := TypeRegistration{PluginID: gamerecipes.ProviderID, TypeID: item.ID, Name: item.Name, Configuration: item.Configuration, Capabilities: item.Capabilities, PortAllocations: item.PortAllocations, Recipe: new(revision.Ref())}
			if provider != nil {
				registration.ProviderID = provider.Record.Manifest.ID
			}
			result = append(result, registration)
		}
	}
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

func (m *Manager) RecipeRevisions() ([]gamerecipes.Revision, error) {
	m.mu.Lock()
	store := m.recipeStore
	m.mu.Unlock()
	if store == nil {
		return nil, errors.New("recipe registry unavailable")
	}
	return store.List()
}

func (m *Manager) ResolveRecipe(ref gamerecipes.Ref) (gamerecipes.Revision, error) {
	m.mu.Lock()
	store := m.recipeStore
	m.mu.Unlock()
	if store == nil {
		return gamerecipes.Revision{}, errors.New("recipe registry unavailable")
	}
	return store.Resolve(ref)
}

func (m *Manager) ResolveRecipeProvider(ref gamerecipes.Ref) (*RecipeProvider, error) {
	revision, err := m.ResolveRecipe(ref)
	if err != nil {
		return nil, err
	}
	return m.resolveRecipeProvider(revision), nil
}

func (m *Manager) resolveRecipeProvider(revision gamerecipes.Revision) *RecipeProvider {
	binding := revision.Document.Provider
	if binding == nil {
		return nil
	}
	m.mu.Lock()
	record, installed := m.state.Records[binding.PluginID]
	m.mu.Unlock()
	if !installed || !sdk.VersionMatches(record.Manifest.Version, binding.VersionRange) {
		return nil
	}
	for _, candidate := range record.Manifest.ProviderBindings {
		if candidate.TypeID != revision.Document.TypeID() || !sdk.VersionMatches(revision.Document.Version, candidate.RecipeVersionRange) || !providerCapabilitiesWithin(revision.Document.Capabilities, candidate.Capabilities) {
			continue
		}
		return &RecipeProvider{Record: record, Binding: candidate}
	}
	return nil
}

func providerCapabilitiesWithin(allowed, offered sdk.Capabilities) bool {
	if offered.Console || offered.Files || offered.Backups || (offered.Players && !allowed.Players) || (offered.Addons && !allowed.Addons) {
		return false
	}
	declared := make(map[string]sdk.MetricDescriptor, len(allowed.Metrics))
	for _, metric := range allowed.Metrics {
		declared[metric.ID] = metric
	}
	for _, metric := range offered.Metrics {
		if declared[metric.ID] != metric {
			return false
		}
	}
	return true
}

func recipeCapabilities(allowed sdk.Capabilities, provider *RecipeProvider) sdk.Capabilities {
	if provider == nil {
		allowed.Players = false
		allowed.Addons = false
		allowed.Metrics = nil
		return allowed
	}
	offered := provider.Binding.Capabilities
	allowed.Players = allowed.Players && offered.Players
	allowed.Addons = allowed.Addons && offered.Addons
	metrics := make([]sdk.MetricDescriptor, 0, len(allowed.Metrics))
	for _, metric := range allowed.Metrics {
		if slices.Contains(offered.Metrics, metric) {
			metrics = append(metrics, metric)
		}
	}
	allowed.Metrics = metrics
	return allowed
}

func (m *Manager) validateManifestTypeIDs(manifest sdk.Manifest) error {
	if manifest.ID == gamerecipes.ProviderID {
		return errors.New("plugin ID game-recipes is reserved for the built-in recipe engine")
	}
	m.mu.Lock()
	store := m.recipeStore
	for owner, record := range m.state.Records {
		if owner == manifest.ID {
			continue
		}
		for _, current := range record.Manifest.Types {
			for _, candidate := range manifest.Types {
				if current.ID == candidate.ID {
					m.mu.Unlock()
					return fmt.Errorf("server type ID %q is already owned by plugin %q", candidate.ID, owner)
				}
			}
		}
	}
	m.mu.Unlock()
	if store == nil {
		return nil
	}
	revisions, err := store.List()
	if err != nil {
		return err
	}
	for _, revision := range revisions {
		for _, candidate := range manifest.Types {
			if candidate.ID == revision.Document.TypeID() {
				return fmt.Errorf("server type ID %q is already owned by the recipe registry", candidate.ID)
			}
		}
	}
	return nil
}

func (m *Manager) ResolveType(pluginID, typeID string, ref *gamerecipes.Ref) (sdk.ServerType, error) {
	if pluginID == gamerecipes.ProviderID {
		if ref == nil || ref.ID == "" {
			return sdk.ServerType{}, errors.New("recipe revision pin required")
		}
		m.mu.Lock()
		store := m.recipeStore
		m.mu.Unlock()
		if store == nil {
			return sdk.ServerType{}, errors.New("recipe registry unavailable")
		}
		revision, err := store.Resolve(*ref)
		if err != nil {
			return sdk.ServerType{}, err
		}
		if revision.Document.TypeID() != typeID {
			return sdk.ServerType{}, errors.New("recipe pin does not match server type")
		}
		serverType := revision.ServerType()
		serverType.Capabilities = recipeCapabilities(revision.Document.Capabilities, m.resolveRecipeProvider(revision))
		return serverType, nil
	}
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

func compareRecipeVersions(a, b string) int {
	left, right := strings.Split(a, "."), strings.Split(b, ".")
	for i := range 3 {
		if cmp := compareNumericVersion(left[i], right[i]); cmp != 0 {
			return cmp
		}
	}
	return 0
}

func compareNumericVersion(a, b string) int {
	if len(a) < len(b) || len(a) == len(b) && a < b {
		return -1
	}
	if len(a) > len(b) || a > b {
		return 1
	}
	return 0
}
