package pluginsdk

import (
	"runtime"
	"testing"
)

func iconManifest() Manifest {
	return Manifest{
		SchemaVersion: SchemaVersion, ProtocolMajor: ProtocolMajor,
		ID: "icon-test", Name: "Icon test", Version: "1.0.0", NaviServerRange: "*",
		EntryPoint: "plugin", Platforms: []Platform{{OS: runtime.GOOS, Arch: runtime.GOARCH}},
		Types: []ServerType{{ID: "game", Name: "Game", Configuration: Schema{Type: "object"}}},
	}
}

func TestManifestAndTypeIconsMustBeSafeRelativePNGs(t *testing.T) {
	for _, path := range []string{"assets/icon.png", "icon.png"} {
		manifest := iconManifest()
		manifest.Icon = path
		manifest.Types[0].Icon = "type/game.png"
		if err := ValidateManifest(manifest); err != nil {
			t.Fatalf("valid icon paths rejected: %v", err)
		}
	}

	for _, path := range []string{"https://example.test/icon.png", "../icon.png", "assets\\icon.png", "assets/icon.svg", ".private/icon.png", "manifest.json"} {
		manifest := iconManifest()
		manifest.Icon = path
		if err := ValidateManifest(manifest); err == nil {
			t.Errorf("accepted unsafe manifest icon %q", path)
		}
		manifest = iconManifest()
		manifest.Types[0].Icon = path
		if err := ValidateManifest(manifest); err == nil {
			t.Errorf("accepted unsafe type icon %q", path)
		}
	}
}
