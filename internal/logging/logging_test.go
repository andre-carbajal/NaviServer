package logging

import (
	"bytes"
	"encoding/json"
	"log"
	"log/slog"
	"net/url"
	"strings"
	"testing"
)

func TestConsoleHandlerFormatAndComponent(t *testing.T) {
	var buf bytes.Buffer
	InitWithOptions(Options{
		Level:  slog.LevelDebug,
		Format: "text",
		Color:  false,
		Output: &buf,
	})

	Component("server").Info("started", "id", "abc123", "name", "Survival SMP", "port", 25565)

	got := strings.TrimSpace(buf.String())
	if !strings.Contains(got, " INF [server] started id=abc123 name=\"Survival SMP\" port=25565") {
		t.Fatalf("unexpected console log line: %q", got)
	}
	// Ensure component is not duplicated in key=val attrs.
	if strings.Contains(got, "component=") {
		t.Fatalf("component should not be duplicated in attrs: %q", got)
	}
}

func TestConsoleHandlerColorAndLevels(t *testing.T) {
	var buf bytes.Buffer
	InitWithOptions(Options{
		Level:  slog.LevelDebug,
		Format: "text",
		Color:  true,
		Output: &buf,
	})

	l := Component("http")
	l.Debug("poll")
	l.Warn("rate limited")
	l.Error("panic")

	out := buf.String()
	for _, want := range []string{"DBG", "WRN", "ERR", "\x1b["} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected %q in output, got: %q", want, out)
		}
	}
}

func TestJSONHandlerAndSecretRedaction(t *testing.T) {
	var buf bytes.Buffer
	InitWithOptions(Options{
		Level:  slog.LevelDebug,
		Format: "json",
		Color:  false,
		Output: &buf,
	})

	Component("auth").Info("login",
		"user", "admin",
		"token", "eyJhbGciOiJIUzI1NiJ9.secret",
		"api_key", "nvs_123456",
		"password", "hunter2",
		"totp_secret", "JBSWY3DPEHPK3PXP",
		"recovery_code", "ABCD-1234",
		"authorization", "Bearer xyz",
		"cookie", "token=abc",
		"jwt", "rawjwt",
	)

	var record map[string]any
	if err := json.Unmarshal(buf.Bytes(), &record); err != nil {
		t.Fatalf("failed to decode JSON log: %v\nraw: %s", err, buf.String())
	}
	if record["component"] != "auth" {
		t.Fatalf("expected component=auth, got %v", record["component"])
	}
	if record["user"] != "admin" {
		t.Fatalf("expected user=admin, got %v", record["user"])
	}
	for _, k := range []string{"token", "api_key", "password", "totp_secret", "recovery_code", "authorization", "cookie", "jwt"} {
		if record[k] != "***" {
			t.Fatalf("expected %s to be redacted to ***, got %v", k, record[k])
		}
	}
}

func TestConsoleHandlerSecretRedaction(t *testing.T) {
	var buf bytes.Buffer
	InitWithOptions(Options{
		Level:  slog.LevelInfo,
		Format: "text",
		Color:  false,
		Output: &buf,
	})

	Component("tunnel").Info("configured", "secret", "playit-secret-value", "name", "playit")
	out := buf.String()
	if strings.Contains(out, "playit-secret-value") {
		t.Fatalf("secret leaked in console output: %q", out)
	}
	if !strings.Contains(out, "secret=***") {
		t.Fatalf("expected secret=*** in console output: %q", out)
	}
}

func TestSanitizeURLAndRequestPath(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"/ws/servers/123/console?token=supersecret", "/ws/servers/123/console"},
		{"/ws/servers/123/console?foo=bar&token=supersecret&baz=1", "/ws/servers/123/console?baz=1&foo=bar"},
		{"/servers?page=2", "/servers?page=2"},
		{"/health", "/health"},
	}
	for _, tc := range tests {
		if got := SanitizeURL(tc.in); got != tc.want {
			t.Errorf("SanitizeURL(%q) = %q, want %q", tc.in, got, tc.want)
		}
		u, err := url.Parse(tc.in)
		if err != nil {
			t.Fatalf("url.Parse(%q): %v", tc.in, err)
		}
		if got := SanitizeRequestPath(u); got != tc.want {
			t.Errorf("SanitizeRequestPath(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestPluginStderrWriter(t *testing.T) {
	var buf bytes.Buffer
	InitWithOptions(Options{
		Level:  slog.LevelDebug,
		Format: "text",
		Color:  false,
		Output: &buf,
	})

	w := PluginStderrWriter("minecraft-java")
	_, _ = w.Write([]byte("first "))
	_, _ = w.Write([]byte("line\nsecond line\r\n\n"))

	out := buf.String()
	if !strings.Contains(out, "WRN [plugin] plugin stderr plugin=minecraft-java line=\"first line\"") {
		t.Fatalf("missing first line in plugin stderr output: %q", out)
	}
	if !strings.Contains(out, "WRN [plugin] plugin stderr plugin=minecraft-java line=\"second line\"") {
		t.Fatalf("missing second line in plugin stderr output: %q", out)
	}
}

func TestGormWriter(t *testing.T) {
	var buf bytes.Buffer
	InitWithOptions(Options{
		Level:  slog.LevelDebug,
		Format: "text",
		Color:  false,
		Output: &buf,
	})

	GormWriter().Printf("slow sql\nSELECT * FROM servers\n")
	out := buf.String()
	if !strings.Contains(out, "ERR [db] slow sql SELECT * FROM servers") {
		t.Fatalf("unexpected gorm writer output: %q", out)
	}
}

func TestStdlibLogBridge(t *testing.T) {
	var buf bytes.Buffer
	InitWithOptions(Options{
		Level:  slog.LevelInfo,
		Format: "text",
		Color:  false,
		Output: &buf,
	})

	log.Printf("bridged stdlib message %d", 42)
	if !strings.Contains(buf.String(), "INF bridged stdlib message 42") {
		t.Fatalf("expected stdlib log to route through slog handler, got: %q", buf.String())
	}
}

func TestStartupBannerModes(t *testing.T) {
	info := BannerInfo{
		Version:            "3.0.0",
		Mode:               "headless",
		Dev:                true,
		ListenURL:          "http://localhost:23009",
		BindAddr:           "0.0.0.0:23009",
		ConfigDir:          "/tmp/cfg",
		DatabasePath:       "/tmp/cfg/manager.db",
		Plugins:            []string{"minecraft-java@1.0.0"},
		SFTPStatus:         "enabled (0.0.0.0:2022)",
		AutoStartedTunnels: 2,
	}

	var textBuf bytes.Buffer
	InitWithOptions(Options{Level: slog.LevelInfo, Format: "text", Color: false, Output: &textBuf})
	StartupBanner(info)
	if !strings.Contains(textBuf.String(), "NaviServer 3.0.0 (headless (dev))") || !strings.Contains(textBuf.String(), "minecraft-java@1.0.0") {
		t.Fatalf("unexpected text banner: %q", textBuf.String())
	}

	var jsonBuf bytes.Buffer
	InitWithOptions(Options{Level: slog.LevelInfo, Format: "json", Color: false, Output: &jsonBuf})
	StartupBanner(info)
	var rec map[string]any
	if err := json.Unmarshal(jsonBuf.Bytes(), &rec); err != nil {
		t.Fatalf("expected valid json banner: %v\n%s", err, jsonBuf.String())
	}
	if rec["component"] != "daemon" || rec["version"] != "3.0.0" {
		t.Fatalf("unexpected json banner record: %v", rec)
	}
}

func TestEnvParsing(t *testing.T) {
	if ParseLevel("debug") != slog.LevelDebug {
		t.Fatalf("expected debug")
	}
	if ParseLevel("WARN") != slog.LevelWarn {
		t.Fatalf("expected warn")
	}
	if ParseLevel("error") != slog.LevelError {
		t.Fatalf("expected error")
	}
	if ParseLevel("invalid") != slog.LevelInfo {
		t.Fatalf("expected default info")
	}
	if ParseFormat("JSON") != "json" {
		t.Fatalf("expected json")
	}
	if ParseFormat("anything") != "text" {
		t.Fatalf("expected text")
	}
	if !ResolveColor("always", nil) {
		t.Fatalf("expected color=always to return true")
	}
	if ResolveColor("never", nil) {
		t.Fatalf("expected color=never to return false")
	}
	t.Setenv("NO_COLOR", "1")
	if ResolveColor("auto", nil) {
		t.Fatalf("expected NO_COLOR to disable color in auto mode")
	}
}
