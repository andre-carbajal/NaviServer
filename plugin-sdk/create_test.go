package pluginsdk

import (
	"runtime"
	"testing"
)

func TestCreationContributionManifest(t *testing.T) {
	m := Manifest{SchemaVersion: 1, ID: "fixture", Name: "Fixture", Version: "1.0.0", NaviServerRange: "*", ProtocolMajor: 1, EntryPoint: "plugin", Platforms: []Platform{{OS: runtime.GOOS, Arch: runtime.GOARCH}}, Types: []ServerType{{ID: "game", Name: "Game", Configuration: Schema{Type: "object"}}}, Operations: []OperationDescriptor{{Method: "create.options", Scope: "create", Permission: "admin"}}, UI: []UIContribution{{ID: "create", Title: "Create", Scope: "create", TypeID: "game", Path: "create.html", Operations: []string{"create.options"}}}}
	if err := ValidateManifest(m); err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*Manifest){func(m *Manifest) { m.UI[0].TypeID = "" }, func(m *Manifest) { m.Operations[0].Permission = "console" }, func(m *Manifest) {
		m.UI = append(m.UI, UIContribution{ID: "second", Title: "Second", Scope: "create", TypeID: "game", Path: "other.html"})
	}} {
		copy := m
		copy.UI = append([]UIContribution(nil), m.UI...)
		copy.Operations = append([]OperationDescriptor(nil), m.Operations...)
		mutate(&copy)
		if ValidateManifest(copy) == nil {
			t.Fatal("invalid creation declaration accepted")
		}
	}
}

func TestManifestBindsUIToDeclaredRecipeCapabilities(t *testing.T) {
	m := Manifest{SchemaVersion: 1, ID: "recipe-tools", Name: "Recipe Tools", Version: "1.2.0", NaviServerRange: "*", ProtocolMajor: 1, EntryPoint: "plugin", Platforms: []Platform{{OS: runtime.GOOS, Arch: runtime.GOARCH}}, Types: []ServerType{{ID: "own-game", Name: "Own Game", Configuration: Schema{Type: "object"}}}, ProviderBindings: []TypeBinding{{TypeID: "recipe.example.dedicated", RecipeVersionRange: ">=2.0.0 <3.0.0", Capabilities: Capabilities{Players: true, Metrics: []MetricDescriptor{{ID: "ticks", Name: "Ticks", Type: "integer", Unit: "tick/s"}}}}}, UI: []UIContribution{{ID: "players", Title: "Players", Scope: "server", TypeID: "recipe.example.dedicated", Path: "players.html", RequiresCapabilities: []string{"players", "metric:ticks"}}}}
	if err := ValidateManifest(m); err != nil {
		t.Fatalf("compatible recipe provider manifest rejected: %v", err)
	}
	bad := m
	bad.ProviderBindings = append([]TypeBinding(nil), m.ProviderBindings...)
	bad.ProviderBindings[0].Capabilities.Players = false
	if ValidateManifest(bad) == nil {
		t.Fatal("UI requiring an undeclared provider capability accepted")
	}
	bad = m
	bad.ProviderBindings = append([]TypeBinding(nil), m.ProviderBindings...)
	bad.ProviderBindings[0].RecipeVersionRange = "not-a-range"
	if ValidateManifest(bad) == nil {
		t.Fatal("invalid recipe compatibility range accepted")
	}
	bad = m
	bad.ProviderBindings = append(append([]TypeBinding(nil), m.ProviderBindings...), m.ProviderBindings[0])
	if ValidateManifest(bad) == nil {
		t.Fatal("duplicate type binding accepted")
	}
}

func TestProviderOnlyManifestMayOmitOwnedGameTypes(t *testing.T) {
	manifest := Manifest{
		SchemaVersion: 1, ID: "recipe-tools", Name: "Recipe Tools", Version: "1.2.0",
		NaviServerRange: "*", ProtocolMajor: 1, EntryPoint: "plugin",
		Platforms: []Platform{{OS: runtime.GOOS, Arch: runtime.GOARCH}},
		ProviderBindings: []TypeBinding{{
			TypeID: "recipe.example.dedicated", RecipeVersionRange: ">=2.0.0 <3.0.0",
			Capabilities: Capabilities{Players: true},
		}},
		UI: []UIContribution{{
			ID: "players", Title: "Players", Scope: "server",
			TypeID: "recipe.example.dedicated", Path: "players.html",
			RequiresCapabilities: []string{"players"},
		}},
	}
	if err := ValidateManifest(manifest); err != nil {
		t.Fatalf("provider-only package rejected: %v", err)
	}
	manifest.ProviderBindings = nil
	if err := ValidateManifest(manifest); err == nil {
		t.Fatal("manifest without owned types or provider bindings accepted")
	}
}

func TestValidateManifestAcceptsNestedUIResourcesAndRejectsUnsafePaths(t *testing.T) {
	manifest := Manifest{
		SchemaVersion: SchemaVersion, ProtocolMajor: ProtocolMajor,
		ID: "fixture", Name: "Fixture", Version: "1.0.0",
		NaviServerRange: "*", EntryPoint: "bin/plugin.exe",
		Platforms: []Platform{{OS: runtime.GOOS, Arch: runtime.GOARCH}},
		Types:     []ServerType{{ID: "game", Name: "Game", Configuration: Schema{Type: "object"}}},
		UI: []UIContribution{{
			ID: "create", Title: "Create", Scope: "create", TypeID: "game",
			Path:      "ui/create.html",
			Resources: []string{"assets/loaders/vanilla.webp", "assets/loaders/paper.webp"},
		}},
	}
	if err := ValidateManifest(manifest); err != nil {
		t.Fatalf("manifest with nested POSIX UI resources rejected: %v", err)
	}
	for _, invalid := range []string{`assets\loaders\vanilla.webp`, `C:/bad.webp`, `/absolute.webp`, `../escape.webp`, `.hidden.webp`} {
		bad := manifest
		bad.UI = []UIContribution{{
			ID: "create", Title: "Create", Scope: "create", TypeID: "game",
			Path: "ui/create.html", Resources: []string{invalid},
		}}
		if ValidateManifest(bad) == nil {
			t.Fatalf("unsafe UI resource %q accepted", invalid)
		}
	}
}
