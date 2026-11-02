package plugins

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	sdk "github.com/andre-carbajal/NaviServer/plugin-sdk"
	games "naviserver/internal/recipes"
)

func recipeFixture(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "recipes", "testdata", "minimal-v1.json"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func providerRecipeFixture(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "recipes", "testdata", "provider-v2.json"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestRecipeTypesJoinPluginTypeRegistryAndPinRevision(t *testing.T) {
	root := t.TempDir()
	manager, err := NewManager(filepath.Join(root, "plugins"))
	if err != nil {
		t.Fatal(err)
	}
	store, err := games.NewStore(filepath.Join(root, "recipes"))
	if err != nil {
		t.Fatal(err)
	}
	manager.SetRecipeStore(store)
	first, err := manager.ImportRecipe(recipeFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	secondDocument := bytes.Replace(recipeFixture(t), []byte(`"version": "1.0.0"`), []byte(`"version": "1.10.0"`), 1)
	second, err := manager.ImportRecipe(secondDocument)
	if err != nil {
		t.Fatal(err)
	}
	types, err := manager.ServerTypes()
	if err != nil {
		t.Fatal(err)
	}
	if len(types) != 1 || types[0].PluginID != games.ProviderID || types[0].TypeID != "recipe.example.dedicated" || types[0].Recipe == nil || types[0].Recipe.Version != "1.10.0" {
		t.Fatalf("expected the newest recipe revision in type registry: %#v", types)
	}
	firstRef := first.Ref()
	resolved, err := manager.ResolveType(games.ProviderID, types[0].TypeID, &firstRef)
	if err != nil || resolved.ID != first.ServerType().ID {
		t.Fatalf("old immutable pin should still resolve: %#v, %v", resolved, err)
	}
	secondRef := second.Ref()
	if _, err := manager.ResolveType(games.ProviderID, types[0].TypeID, &secondRef); err != nil {
		t.Fatalf("latest pin should resolve: %v", err)
	}
}

func TestRecipeRegistryRejectsPluginTypeCollision(t *testing.T) {
	root := t.TempDir()
	manager, err := NewManager(filepath.Join(root, "plugins"))
	if err != nil {
		t.Fatal(err)
	}
	store, err := games.NewStore(filepath.Join(root, "recipes"))
	if err != nil {
		t.Fatal(err)
	}
	manager.SetRecipeStore(store)
	manager.state.Records["claimed"] = Record{Manifest: sdk.Manifest{ID: "claimed", Types: []sdk.ServerType{{ID: "recipe.example.dedicated"}}}}
	if _, err := manager.ImportRecipe(recipeFixture(t)); err == nil {
		t.Fatal("recipe imported a type ID already owned by a plugin")
	}
	duplicateOwner := sdk.Manifest{ID: "second-owner", Types: []sdk.ServerType{{ID: "recipe.example.dedicated"}}}
	if err := manager.validateManifestTypeIDs(duplicateOwner); err == nil || !strings.Contains(err.Error(), "already owned by plugin") {
		t.Fatalf("second plugin claimed an existing type ID: %v", err)
	}
	manifest := sdk.Manifest{ID: "game-recipes", Types: []sdk.ServerType{{ID: "example"}}}
	if err := manager.validateManifestTypeIDs(manifest); err == nil {
		t.Fatal("plugin used reserved built-in recipe owner ID")
	}
}

func TestRecipeProviderBindingRequiresBothVersionsAndCapabilitySubset(t *testing.T) {
	root := t.TempDir()
	manager, err := NewManager(filepath.Join(root, "plugins"))
	if err != nil {
		t.Fatal(err)
	}
	store, err := games.NewStore(filepath.Join(root, "recipes"))
	if err != nil {
		t.Fatal(err)
	}
	manager.SetRecipeStore(store)
	revision, err := manager.ImportRecipe(providerRecipeFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	metric := sdk.MetricDescriptor{ID: "ticks", Name: "Ticks", Type: "integer", Unit: "tick/s"}
	manifest := sdk.Manifest{ID: "recipe-tools", Version: "1.2.0", ProviderBindings: []sdk.TypeBinding{{TypeID: revision.Document.TypeID(), RecipeVersionRange: ">=2.0.0 <3.0.0", Capabilities: sdk.Capabilities{Players: true, Metrics: []sdk.MetricDescriptor{metric}}}}}
	manager.state.Records[manifest.ID] = Record{Manifest: manifest, Version: manifest.Version}
	manager.state.Records["other-tools"] = Record{Manifest: sdk.Manifest{ID: "other-tools", Version: "1.0.0", ProviderBindings: []sdk.TypeBinding{{TypeID: revision.Document.TypeID(), RecipeVersionRange: "*", Capabilities: sdk.Capabilities{Players: true, Addons: true}}}}}

	provider, err := manager.ResolveRecipeProvider(revision.Ref())
	if err != nil || provider == nil || provider.Record.Manifest.ID != "recipe-tools" {
		t.Fatalf("recipe-authorized provider not resolved: %#v %v", provider, err)
	}
	ref := revision.Ref()
	serverType, err := manager.ResolveType(games.ProviderID, revision.Document.TypeID(), &ref)
	if err != nil || !serverType.Capabilities.Players || serverType.Capabilities.Addons || len(serverType.Capabilities.Metrics) != 1 {
		t.Fatalf("provider capability intersection incorrect: %#v %v", serverType.Capabilities, err)
	}
	types, err := manager.ServerTypes()
	if err != nil || len(types) != 1 || types[0].ProviderID != "recipe-tools" || !types[0].Capabilities.Players || types[0].Capabilities.Addons {
		t.Fatalf("type registry selected an unauthorized provider or capability: %#v %v", types, err)
	}

	incompatible := manifest
	incompatible.Version = "2.0.0"
	manager.state.Records[manifest.ID] = Record{Manifest: incompatible, Version: incompatible.Version}
	provider, err = manager.ResolveRecipeProvider(ref)
	serverType, typeErr := manager.ResolveType(games.ProviderID, revision.Document.TypeID(), &ref)
	if err != nil || provider != nil || typeErr != nil || serverType.Capabilities.Players || len(serverType.Capabilities.Metrics) != 0 {
		t.Fatalf("incompatible provider/capabilities remained active: %#v %#v %v %v", provider, serverType.Capabilities, err, typeErr)
	}

	incompatible = manifest
	incompatible.ProviderBindings = []sdk.TypeBinding{{TypeID: revision.Document.TypeID(), RecipeVersionRange: "<2.0.0", Capabilities: manifest.ProviderBindings[0].Capabilities}}
	manager.state.Records[manifest.ID] = Record{Manifest: incompatible, Version: manifest.Version}
	provider, err = manager.ResolveRecipeProvider(revision.Ref())
	if err != nil || provider != nil {
		t.Fatalf("recipe-version-incompatible provider resolved: %#v %v", provider, err)
	}

	incompatible = manifest
	incompatible.ProviderBindings = []sdk.TypeBinding{{TypeID: revision.Document.TypeID(), RecipeVersionRange: "*", Capabilities: sdk.Capabilities{Players: true, Metrics: []sdk.MetricDescriptor{{ID: "ticks", Name: "Forged label", Type: "integer"}}}}}
	manager.state.Records[manifest.ID] = Record{Manifest: incompatible, Version: manifest.Version}
	provider, err = manager.ResolveRecipeProvider(revision.Ref())
	if err != nil || provider != nil {
		t.Fatalf("provider capability outside recipe allowlist resolved: %#v %v", provider, err)
	}
}
