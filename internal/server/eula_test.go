package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	sdk "github.com/andre-carbajal/naviserver-plugin-sdk"
	"naviserver/internal/domain"
	"naviserver/internal/storage"
)

func TestAcceptJavaEULAUpdatesManagedFileAndAuditableConsent(t *testing.T) {
	root := t.TempDir()
	servers := filepath.Join(root, "servers")
	serverDir := filepath.Join(servers, "java-one")
	if err := os.MkdirAll(serverDir, 0o700); err != nil {
		t.Fatal(err)
	}
	store, err := storage.NewGormStore(filepath.Join(root, "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err = store.SaveServer(&domain.Server{ID: "java-one", Name: "Java", FolderName: "java-one", PluginID: "minecraft-java", TypeID: "minecraft-java", Loader: "paper", Status: "STOPPED", Consent: json.RawMessage(`[ {"id":"provider-terms","version":"1","userId":"admin","acceptedAt":"2026-10-01T00:00:00Z"} ]`), CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	original := "# Keep this comment\neula=false\nother=value\n"
	if err = os.WriteFile(filepath.Join(serverDir, "eula.txt"), []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	manager := NewManager(servers, store, nil)

	accepted, err := manager.JavaEULAAccepted("java-one")
	if err != nil || accepted {
		t.Fatalf("before acceptance: accepted=%v err=%v", accepted, err)
	}
	if err = manager.AcceptJavaEULA("java-one", "console-user"); err != nil {
		t.Fatal(err)
	}
	accepted, err = manager.JavaEULAAccepted("java-one")
	if err != nil || !accepted {
		t.Fatalf("after acceptance: accepted=%v err=%v", accepted, err)
	}
	content, err := os.ReadFile(filepath.Join(serverDir, "eula.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "# Keep this comment\neula=true\nother=value\n" {
		t.Fatalf("unexpected eula.txt: %q", content)
	}
	updated, err := store.GetServerByID("java-one")
	if err != nil {
		t.Fatal(err)
	}
	var receipts []sdk.ConsentReceipt
	if err = json.Unmarshal(updated.Consent, &receipts); err != nil {
		t.Fatal(err)
	}
	if len(receipts) != 2 || receipts[0].ID != "provider-terms" || receipts[1].ID != JavaEULAConsentID || receipts[1].Version != "current" || receipts[1].UserID != "console-user" || receipts[1].AcceptedAt == "" {
		t.Fatalf("consent receipts were not preserved and attributed: %+v", receipts)
	}
}

func TestAcceptJavaEULARejectsUnauthorizedStateAndNonJava(t *testing.T) {
	root := t.TempDir()
	servers := filepath.Join(root, "servers")
	for _, name := range []string{"java-running", "bedrock"} {
		if err := os.MkdirAll(filepath.Join(servers, name), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	store, err := storage.NewGormStore(filepath.Join(root, "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	for _, srv := range []domain.Server{
		{ID: "java-running", Name: "Java", FolderName: "java-running", PluginID: "minecraft-java", TypeID: "minecraft-java", Loader: "vanilla", Status: "RUNNING", CreatedAt: time.Now()},
		{ID: "bedrock", Name: "Bedrock", FolderName: "bedrock", PluginID: "minecraft-bedrock", TypeID: "minecraft-bedrock", Status: "STOPPED", CreatedAt: time.Now()},
	} {
		if err := store.SaveServer(&srv); err != nil {
			t.Fatal(err)
		}
	}
	manager := NewManager(servers, store, nil)
	for _, tc := range []struct {
		content  string
		accepted bool
	}{
		{"eula=true\neula=false\n", false},
		{"# eula=false\neula=true\n", true},
	} {
		if err := os.WriteFile(filepath.Join(servers, "java-running", "eula.txt"), []byte(tc.content), 0o600); err != nil {
			t.Fatal(err)
		}
		accepted, err := manager.JavaEULAAccepted("java-running")
		if err != nil || accepted != tc.accepted {
			t.Fatalf("eula content %q: accepted=%v err=%v", tc.content, accepted, err)
		}
	}
	for _, tc := range []struct{ id, user string }{{"missing", "admin"}, {"java-running", "admin"}, {"bedrock", "admin"}, {"java-running", ""}} {
		if err := manager.AcceptJavaEULA(tc.id, tc.user); err == nil {
			t.Fatalf("accepted invalid EULA request for %s", tc.id)
		}
	}
	if !strings.Contains(ErrJavaEULARequired.Error(), "authenticated server page") {
		t.Fatalf("CLI-facing error lacks actionable direction: %v", ErrJavaEULARequired)
	}
}
