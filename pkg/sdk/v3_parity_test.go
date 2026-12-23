package sdk

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestV3ParitySDKMethods(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.Method + " " + r.URL.Path {
		case "GET /audit-logs":
			if r.URL.Query().Get("action") != "server.start" || r.URL.Query().Get("limit") != "10" {
				t.Errorf("unexpected audit query: %s", r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(`{"logs":[{"id":"a1","action":"server.start"}],"total":1,"limit":10,"offset":0}`))
		case "GET /servers/srv-1/audit-logs":
			_, _ = w.Write([]byte(`{"logs":[{"id":"a2","server_id":"srv-1","action":"server.stop"}],"total":1,"limit":50,"offset":0}`))
		case "GET /servers/srv-1/schedules":
			_, _ = w.Write([]byte(`{"schedules":[{"id":"sch-1","server_id":"srv-1","name":"Nightly","cron_expression":"0 3 * * *","enabled":true}]}`))
		case "POST /servers/srv-1/schedules":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"schedule":{"id":"sch-2","server_id":"srv-1","name":"Hourly","cron_expression":"0 * * * *","enabled":true}}`))
		case "DELETE /servers/srv-1/schedules/sch-1":
			_, _ = w.Write([]byte(`{"deleted":true}`))
		case "POST /servers/srv-1/schedules/sch-1/run":
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte(`{"run":{"id":"run-1","schedule_id":"sch-1","status":"running"}}`))
		case "GET /webhooks":
			_, _ = w.Write([]byte(`{"webhooks":[{"id":"wh-1","name":"Global","format":"json","events":["server.started"],"enabled":true}]}`))
		case "POST /webhooks":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"webhook":{"id":"wh-2","name":"Alerts","format":"discord","events":["server.crashed"],"enabled":true}}`))
		case "DELETE /webhooks/wh-1":
			_, _ = w.Write([]byte(`{"deleted":true}`))
		case "POST /webhooks/wh-1/test":
			_, _ = w.Write([]byte(`{"delivery":{"id":"del-1","webhook_id":"wh-1","status_code":200,"success":true}}`))
		case "GET /servers/srv-1/webhooks":
			_, _ = w.Write([]byte(`{"webhooks":[{"id":"wh-s1","name":"SrvHook","format":"json","events":["server.stopped"],"enabled":true}]}`))
		case "GET /tunnels":
			_, _ = w.Write([]byte(`{"tunnels":[{"id":"tun-1","name":"CF","provider":"cloudflared","status":"stopped","local_port":25565}]}`))
		case "POST /tunnels/tun-1/start":
			_, _ = w.Write([]byte(`{"tunnel":{"id":"tun-1","name":"CF","provider":"cloudflared","status":"running","local_port":25565}}`))
		case "POST /tunnels/tun-1/stop":
			_, _ = w.Write([]byte(`{"tunnel":{"id":"tun-1","name":"CF","provider":"cloudflared","status":"stopped","local_port":25565}}`))
		case "GET /settings/sftp":
			_, _ = w.Write([]byte(`{"enabled":true,"bind_address":"0.0.0.0","port":2022,"running":true,"host_fingerprint":"SHA256:abc"}`))
		case "POST /recipes/import-egg":
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["content"] == "" {
				http.Error(w, "empty", http.StatusBadRequest)
				return
			}
			_, _ = w.Write([]byte(`{"recipe":{"id":"demo","schemaVersion":2},"warnings":["w1"],"converted_fields":["name"]}`))
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.String())
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c := NewClient(srv.URL)

	if logs, err := c.ListAuditLogs(AuditLogFilter{Action: "server.start", Limit: 10}); err != nil || len(logs.Logs) != 1 {
		t.Fatalf("ListAuditLogs failed: %+v, %v", logs, err)
	}
	if logs, err := c.ListServerAuditLogs("srv-1", AuditLogFilter{}); err != nil || len(logs.Logs) != 1 {
		t.Fatalf("ListServerAuditLogs failed: %+v, %v", logs, err)
	}
	if schs, err := c.ListSchedules("srv-1"); err != nil || len(schs) != 1 {
		t.Fatalf("ListSchedules failed: %+v, %v", schs, err)
	}
	if sch, err := c.CreateSchedule("srv-1", CreateScheduleRequest{Name: "Hourly", CronExpression: "0 * * * *"}); err != nil || sch.ID != "sch-2" {
		t.Fatalf("CreateSchedule failed: %+v, %v", sch, err)
	}
	if err := c.DeleteSchedule("srv-1", "sch-1"); err != nil {
		t.Fatalf("DeleteSchedule failed: %v", err)
	}
	if run, err := c.RunSchedule("srv-1", "sch-1"); err != nil || run.ID != "run-1" {
		t.Fatalf("RunSchedule failed: %+v, %v", run, err)
	}
	if hooks, err := c.ListWebhooks(""); err != nil || len(hooks) != 1 {
		t.Fatalf("ListWebhooks global failed: %+v, %v", hooks, err)
	}
	if hooks, err := c.ListWebhooks("srv-1"); err != nil || len(hooks) != 1 || hooks[0].ID != "wh-s1" {
		t.Fatalf("ListWebhooks server failed: %+v, %v", hooks, err)
	}
	if hook, err := c.CreateWebhook("", CreateWebhookRequest{Name: "Alerts", URL: "https://example.com/hook", Events: []string{"server.crashed"}}); err != nil || hook.ID != "wh-2" {
		t.Fatalf("CreateWebhook failed: %+v, %v", hook, err)
	}
	if del, err := c.TestWebhook("", "wh-1"); err != nil || !del.Success {
		t.Fatalf("TestWebhook failed: %+v, %v", del, err)
	}
	if err := c.DeleteWebhook("", "wh-1"); err != nil {
		t.Fatalf("DeleteWebhook failed: %v", err)
	}
	if tuns, err := c.ListTunnels(); err != nil || len(tuns) != 1 {
		t.Fatalf("ListTunnels failed: %+v, %v", tuns, err)
	}
	if tun, err := c.StartTunnel("tun-1"); err != nil || tun.Status != "running" {
		t.Fatalf("StartTunnel failed: %+v, %v", tun, err)
	}
	if tun, err := c.StopTunnel("tun-1"); err != nil || tun.Status != "stopped" {
		t.Fatalf("StopTunnel failed: %+v, %v", tun, err)
	}
	if sftp, err := c.GetSFTPSettings(); err != nil || !sftp.Running || sftp.Port != 2022 {
		t.Fatalf("GetSFTPSettings failed: %+v, %v", sftp, err)
	}
	if imp, err := c.ImportEgg(`{"name":"demo"}`, "json"); err != nil || len(imp.Warnings) != 1 {
		t.Fatalf("ImportEgg failed: %+v, %v", imp, err)
	}
}
