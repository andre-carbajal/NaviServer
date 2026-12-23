package cmd

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"naviserver/internal/recipes"
	"naviserver/pkg/sdk"
)

func TestCLIRecipeValidateAndImportEggOffline(t *testing.T) {
	outputFormat = "json"
	tmpDir := t.TempDir()

	// Test recipe validate against existing valid fixture.
	validFixture := filepath.Join("..", "..", "recipes", "testdata", "minimal-v1.json")
	if err := handleRecipeValidate(validFixture); err != nil {
		t.Fatalf("handleRecipeValidate failed on valid fixture: %v", err)
	}

	// Test recipe validate against invalid JSON.
	badFile := filepath.Join(tmpDir, "bad.json")
	if err := os.WriteFile(badFile, []byte(`{"invalid":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := handleRecipeValidate(badFile); err == nil {
		t.Fatal("expected validation error for invalid recipe file")
	}

	// Test recipe import-egg with --out.
	eggFile := filepath.Join(tmpDir, "egg.json")
	eggContent := `{
		"meta": {"version": "PTDL_v2"},
		"name": "CLI Test Game",
		"startup": "./game --port {{SERVER_PORT}}",
		"scripts": {"installation": {"script": "echo omit me"}},
		"config": {"stop": "stop"}
	}`
	if err := os.WriteFile(eggFile, []byte(eggContent), 0600); err != nil {
		t.Fatal(err)
	}

	outFile := filepath.Join(tmpDir, "recipe-out.json")
	if err := handleRecipeImportEgg(eggFile, outFile); err != nil {
		t.Fatalf("handleRecipeImportEgg failed: %v", err)
	}

	written, err := os.ReadFile(outFile)
	if err != nil {
		t.Fatalf("failed to read output recipe: %v", err)
	}
	if _, err := recipes.Parse(written); err != nil {
		t.Fatalf("written recipe failed recipes.Parse: %v", err)
	}
}

func TestCLIV3ParityHandlers(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.Method + " " + r.URL.Path {
		case "GET /audit-logs":
			_, _ = w.Write([]byte(`{"logs":[{"id":"a1","actor_username":"admin","action":"server.start","resource_type":"server","resource_id":"s1","server_id":"s1"}],"total":1,"limit":50,"offset":0}`))
		case "GET /servers/s1/schedules":
			_, _ = w.Write([]byte(`{"schedules":[{"id":"sch-1","server_id":"s1","name":"Daily","cron_expression":"0 0 * * *","enabled":true,"last_status":"idle"}]}`))
		case "POST /servers/s1/schedules/sch-1/run":
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"run":{"id":"run-1","schedule_id":"sch-1","status":"running"}}`))
		case "DELETE /servers/s1/schedules/sch-1":
			_, _ = w.Write([]byte(`{"deleted":true}`))
		case "GET /webhooks":
			_, _ = w.Write([]byte(`{"webhooks":[{"id":"wh-1","name":"Global","format":"json","events":["server.started"],"enabled":true}]}`))
		case "POST /webhooks/wh-1/test":
			_, _ = w.Write([]byte(`{"delivery":{"id":"d1","webhook_id":"wh-1","status_code":200,"success":true}}`))
		case "DELETE /webhooks/wh-1":
			_, _ = w.Write([]byte(`{"deleted":true}`))
		case "GET /tunnels":
			_, _ = w.Write([]byte(`{"tunnels":[{"id":"t1","name":"CF","provider":"cloudflared","status":"stopped","local_port":25565}]}`))
		case "POST /tunnels/t1/start":
			_, _ = w.Write([]byte(`{"tunnel":{"id":"t1","name":"CF","provider":"cloudflared","status":"running","local_port":25565}}`))
		case "POST /tunnels/t1/stop":
			_, _ = w.Write([]byte(`{"tunnel":{"id":"t1","name":"CF","provider":"cloudflared","status":"stopped","local_port":25565}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	Client = sdk.NewClient(srv.URL)
	outputFormat = "table"

	if err := handleAuditList("", "", 50); err != nil {
		t.Fatalf("handleAuditList failed: %v", err)
	}
	if err := handleScheduleList("s1"); err != nil {
		t.Fatalf("handleScheduleList failed: %v", err)
	}
	if err := handleScheduleRun("s1", "sch-1"); err != nil {
		t.Fatalf("handleScheduleRun failed: %v", err)
	}
	if err := handleScheduleDelete("s1", "sch-1"); err != nil {
		t.Fatalf("handleScheduleDelete failed: %v", err)
	}
	if err := handleWebhookList(""); err != nil {
		t.Fatalf("handleWebhookList failed: %v", err)
	}
	if err := handleWebhookTest("", "wh-1"); err != nil {
		t.Fatalf("handleWebhookTest failed: %v", err)
	}
	if err := handleWebhookDelete("", "wh-1"); err != nil {
		t.Fatalf("handleWebhookDelete failed: %v", err)
	}
	if err := handleTunnelList(); err != nil {
		t.Fatalf("handleTunnelList failed: %v", err)
	}
	if err := handleTunnelStart("t1"); err != nil {
		t.Fatalf("handleTunnelStart failed: %v", err)
	}
	if err := handleTunnelStop("t1"); err != nil {
		t.Fatalf("handleTunnelStop failed: %v", err)
	}
}
