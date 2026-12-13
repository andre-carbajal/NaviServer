package java

import (
	"context"
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
)

func TestCreationContributionAndEmbeddedAsset(t *testing.T) {
	m := Manifest()
	if len(m.UI) != 1 || m.UI[0].Scope != "create" || m.UI[0].TypeID != ID || m.UI[0].Path != "create.html" || len(m.Operations) != 1 || m.Operations[0].Permission != "admin" {
		t.Fatalf("creation contract missing: %+v", m)
	}
	if len(m.UI[0].Resources) != 5 {
		t.Fatalf("expected 5 loader icon resources, got %#v", m.UI[0].Resources)
	}
	for _, loaderName := range []string{"vanilla", "paper", "fabric", "forge", "neoforge"} {
		expectedPath := "assets/loaders/" + loaderName + ".webp"
		found := false
		for _, res := range m.UI[0].Resources {
			if res == expectedPath {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("manifest missing loader icon resource %s", expectedPath)
		}
		if !strings.Contains(string(CreationHTML), expectedPath) {
			t.Fatalf("create.html missing loader icon reference %s", expectedPath)
		}
	}
	for _, token := range []string{"naviserver:init", "naviserver:ready", "naviserver:draft", "create.options", "ticket!==generation", "No supported versions", "[hidden]{display:none}", "snapshotLabel", "unstableLabel", "Retry provider options", "naviserver:busy"} {
		if !strings.Contains(string(CreationHTML), token) {
			t.Fatalf("missing HTML safeguard %s", token)
		}
	}
	if strings.Contains(string(CreationHTML), "#111827") || strings.Contains(string(CreationHTML), "background:") {
		t.Fatal("creation UI must inherit NaviServer theme colors")
	}
	for _, removed := range []string{"Ready. Review consent and create in NaviServer.", "Existing installation path", "importPath", "import existing installation", "<summary>Advanced</summary>"} {
		if strings.Contains(string(CreationHTML), removed) {
			t.Fatalf("removed creation UI still contains %q", removed)
		}
	}
}
func TestCreationOptionsRejectInvalidTypeAndLoaderWithoutInstallation(t *testing.T) {
	for _, raw := range []string{`{"typeId":"other","params":{"loader":"vanilla"}}`, `{"typeId":"minecraft-java","params":{"loader":"invalid","directory":"/tmp/ignored","consent":[]}}`} {
		if _, err := Handle(context.Background(), "create.options", json.RawMessage(raw)); err == nil {
			t.Fatalf("invalid creation request accepted: %s", raw)
		}
	}
}

func TestCreationHTMLBehavior(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node unavailable: embedded HTML behavior fixture not executed")
	}
	cmd := exec.Command(node, "create_test.cjs", "create.html")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("embedded HTML behavior failed: %v\n%s", err, output)
	}
}
