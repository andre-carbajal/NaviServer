package bedrock

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
)

func TestCreationOptionsListReleasesAndOptInPreviewsWithoutHostGate(t *testing.T) {
	var metadataCalls, archiveCalls atomic.Int32
	var provider *httptest.Server
	provider = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		metadataCalls.Add(1)
		if r.URL.Path != "/versions.json" {
			archiveCalls.Add(1)
			http.Error(w, "game archives must not be fetched for version options", http.StatusInternalServerError)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"release": map[string]any{"latest": "1.26.52", "versions": []string{"1.26.52", "1.26.51"}},
			"preview": map[string]any{"latest": "1.27.0-preview.2", "versions": []string{"1.27.0-preview.2", "1.27.0-preview.1"}},
		})
	}))
	defer provider.Close()
	a := &Adapter{Client: provider.Client(), MetadataURL: provider.URL + "/versions.json", AllowTestHTTP: true, OS: "linux", Arch: "amd64", Distribution: "fedora", DistributionVersion: "41"}
	result, err := a.Handle(context.Background(), "create.options", json.RawMessage(`{"typeId":"minecraft-bedrock","params":{"includeSnapshots":false}}`))
	if err != nil {
		t.Fatal(err)
	}
	versions, ok := result.(map[string]any)["versions"].([]string)
	if !ok || len(versions) != 2 || versions[0] != "1.26.52" || versions[1] != "1.26.51" {
		t.Fatalf("unexpected current Bedrock options: %#v", result)
	}
	result, err = a.Handle(context.Background(), "create.options", json.RawMessage(`{"typeId":"minecraft-bedrock","params":{"includeSnapshots":true}}`))
	if err != nil {
		t.Fatal(err)
	}
	versions, ok = result.(map[string]any)["versions"].([]string)
	if !ok || len(versions) != 4 || versions[2] != "1.27.0-preview.2" || versions[3] != "1.27.0-preview.1" {
		t.Fatalf("unexpected Bedrock preview options: %#v", result)
	}
	if metadataCalls.Load() != 2 || archiveCalls.Load() != 0 {
		t.Fatalf("catalog lookups made %d requests and %d archive requests", metadataCalls.Load(), archiveCalls.Load())
	}
}

func TestCreationOptionsRejectInvalidOrFailedCatalog(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		status     int
		wantError  string
	}{
		{name: "empty releases", body: `{"release":{"latest":"","versions":[]}}`, status: http.StatusOK, wantError: "invalid Bedrock version catalog"},
		{name: "invalid version id", body: `{"release":{"latest":"1.0.0/../../evil","versions":["1.0.0/../../evil"]}}`, status: http.StatusOK, wantError: "invalid Bedrock version catalog"},
		{name: "metadata failure", body: `provider unavailable`, status: http.StatusServiceUnavailable, wantError: "provider HTTP 503"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var metadataCalls, archiveCalls atomic.Int32
			provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/versions.json" {
					metadataCalls.Add(1)
					w.WriteHeader(tc.status)
					_, _ = w.Write([]byte(tc.body))
					return
				}
				archiveCalls.Add(1)
			}))
			defer provider.Close()
			a := &Adapter{Client: provider.Client(), MetadataURL: provider.URL + "/versions.json", AllowTestHTTP: true, OS: "linux", Arch: "amd64", Distribution: "fedora", DistributionVersion: "41"}
			_, err := a.Handle(context.Background(), "create.options", json.RawMessage(`{"typeId":"minecraft-bedrock"}`))
			if err == nil || !strings.Contains(err.Error(), tc.wantError) {
				t.Fatalf("expected provider error %q, got %v", tc.wantError, err)
			}
			if metadataCalls.Load() != 1 || archiveCalls.Load() != 0 {
				t.Fatalf("metadata lookup made %d metadata and %d archive requests", metadataCalls.Load(), archiveCalls.Load())
			}
		})
	}
}

func TestCreationOptionsRejectWrongType(t *testing.T) {
	a := &Adapter{}
	if _, err := a.Handle(context.Background(), "create.options", json.RawMessage(`{"typeId":"minecraft-java"}`)); err == nil || err.Error() != "invalid creation type" {
		t.Fatalf("invalid type accepted: %v", err)
	}
}

func TestCreationOptionsAllowUnsupportedRuntimeHost(t *testing.T) {
	var calls atomic.Int32
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		_ = json.NewEncoder(w).Encode(map[string]any{"release": map[string]any{"latest": "1.0.0", "versions": []string{"1.0.0"}}})
	}))
	defer provider.Close()
	a := &Adapter{Client: provider.Client(), MetadataURL: provider.URL + "/versions.json", AllowTestHTTP: true, OS: "linux", Arch: "amd64", Distribution: "fedora", DistributionVersion: "41"}
	_, err := a.Handle(context.Background(), "create.options", json.RawMessage(`{"typeId":"minecraft-bedrock"}`))
	if err != nil || calls.Load() != 1 {
		t.Fatalf("creation metadata should be available regardless of runtime host eligibility: err=%v requests=%d", err, calls.Load())
	}
}

func TestCreationHTMLUsesInjectedThemeAndExercisesDraftLifecycle(t *testing.T) {
	for _, token := range []string{"naviserver:init", "naviserver:ready", "naviserver:draft", "create.options", "No compatible Bedrock versions", "Include previews (experimental)", "includeSnapshots", "ticket!==generation", "naviserver:busy"} {
		if !strings.Contains(string(CreationHTML), token) {
			t.Fatalf("missing creation UI safeguard %q", token)
		}
	}
	if strings.Contains(string(CreationHTML), "Retry provider options") || strings.Contains(string(CreationHTML), `id="retry"`) {
		t.Fatal("creation UI must retry transient provider failures automatically, without a retry button")
	}
	for _, removed := range []string{`id="transport"`, `id="gamemode"`, `id="difficulty"`, `id="serverName"`, `id="levelName"`, `id="maxPlayers"`, `<summary>Advanced</summary>`} {
		if strings.Contains(string(CreationHTML), removed) {
			t.Fatalf("creation UI should leave server settings out of creation flow: found %s", removed)
		}
	}
	for _, color := range []string{"#111", "#fff", "#000", "background:"} {
		if strings.Contains(strings.ToLower(string(CreationHTML)), color) {
			t.Fatalf("creation UI hardcodes base styling %q", color)
		}
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node unavailable: embedded HTML behavior fixture not executed")
	}
	cmd := exec.Command(node, "create_test.cjs", "create.html")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("embedded HTML behavior failed: %v\n%s", err, output)
	}
}
