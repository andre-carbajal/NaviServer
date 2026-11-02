package recipes

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWriteFilesRendersTypedValuesWithoutReplacingArtifacts(t *testing.T) {
	root := t.TempDir()
	if err := WriteFiles(root, []FileOutput{{Path: "config/server.json", Content: `{"port":{{var:port}},"enabled":{{var:enabled}}}`}}, map[string]any{"port": 25565, "enabled": true}); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(root, "config", "server.json"))
	if err != nil || string(got) != `{"port":25565,"enabled":true}` {
		t.Fatalf("rendered output = %q, %v", got, err)
	}
	if err := os.WriteFile(filepath.Join(root, "server.bin"), []byte("archive"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := WriteFiles(root, []FileOutput{{Path: "server.bin", Content: "replace"}}, map[string]any{}); err == nil {
		t.Fatal("recipe output replaced an artifact file")
	}
	got, err = os.ReadFile(filepath.Join(root, "server.bin"))
	if err != nil || string(got) != "archive" {
		t.Fatalf("artifact contents changed: %q, %v", got, err)
	}
}

func TestWriteFilesRejectsMissingOrStringVariablesAndUnsafePaths(t *testing.T) {
	for _, test := range []struct {
		name   string
		file   FileOutput
		config map[string]any
	}{
		{name: "missing variable", file: FileOutput{Path: "config.json", Content: `{{var:missing}}`}},
		{name: "string variable", file: FileOutput{Path: "config.json", Content: `{{var:name}}`}, config: map[string]any{"name": "unsafe"}},
		{name: "traversal path", file: FileOutput{Path: "../outside", Content: "bad"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			if err := WriteFiles(root, []FileOutput{test.file}, test.config); err == nil {
				t.Fatal("unsafe recipe output accepted")
			}
			if _, err := os.Stat(filepath.Join(root, "..", "outside")); err == nil && strings.Contains(test.name, "traversal") {
				t.Fatal("output escaped the recipe root")
			}
		})
	}
}
