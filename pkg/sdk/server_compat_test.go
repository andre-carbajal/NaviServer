package sdk

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestServerDTOAcceptsLegacyAndPluginFields(t *testing.T) {
	var legacy Server
	if err := json.Unmarshal([]byte(`{"id":"legacy","name":"World","version":"1.20","loader":"paper","port":25565,"ram":4096,"status":"STOPPED","created_at":"2026-01-01T00:00:00Z"}`), &legacy); err != nil {
		t.Fatal(err)
	}
	if legacy.ID != "legacy" || legacy.Port != 25565 || legacy.PluginID != "" {
		t.Fatalf("legacy response changed: %#v", legacy)
	}
	var pluginServer Server
	if err := json.Unmarshal([]byte(`{"id":"plugin-server","name":"World","version":"2.0","loader":"","port":25565,"ram":2048,"status":"STOPPED","created_at":"2026-01-01T00:00:00Z","pluginId":"minecraft-java","typeId":"minecraft-java","configurationRevision":3,"endpoints":[{"name":"game","protocol":"tcp","port":25565}]}`), &pluginServer); err != nil {
		t.Fatal(err)
	}
	if pluginServer.TypeID != "minecraft-java" || pluginServer.ConfigurationRevision != 3 || len(pluginServer.Endpoints) != 1 || pluginServer.Endpoints[0].Protocol != "tcp" {
		t.Fatalf("plugin server fields did not map to the SDK DTO: %#v", pluginServer)
	}
	encoded, err := json.Marshal(pluginServer)
	if err != nil || !json.Valid(encoded) {
		t.Fatalf("server DTO did not round-trip: %s %v", encoded, err)
	}
	if strings.Contains(string(encoded), `"configuration"`) || strings.Contains(string(encoded), `"consent"`) {
		t.Fatalf("private instance configuration or consent leaked in server DTO: %s", encoded)
	}
}

func TestPluginJobSDKMapsGetAndCancel(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.EscapedPath() != "/plugin-jobs/job%201" {
			t.Errorf("job ID was not escaped: %s", r.URL.EscapedPath())
		}
		switch r.Method {
		case http.MethodGet:
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"job 1","kind":"provision","pluginId":"minecraft-java","state":"succeeded","progress":100,"message":"Operation completed","result":{"id":"server-1"}}`))
		case http.MethodDelete:
			w.WriteHeader(http.StatusAccepted)
		default:
			t.Errorf("unexpected job method %s", r.Method)
			http.Error(w, "not found", http.StatusNotFound)
		}
	}))
	defer server.Close()
	client := NewClient(server.URL)
	job, err := client.GetPluginJob("job 1")
	if err != nil {
		t.Fatal(err)
	}
	result, _ := job.Result.(map[string]any)
	if job.ID != "job 1" || job.State != "succeeded" || result["id"] != "server-1" {
		t.Fatalf("job response did not map: %#v %v", job, err)
	}
	if err := client.CancelPluginJob("job 1"); err != nil {
		t.Fatal(err)
	}
}
