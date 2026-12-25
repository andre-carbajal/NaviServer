package jvm

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"testing"
)

func TestResolveTemurinGitHubAssetURL(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/adoptium/temurin21-binaries/releases/latest" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"assets": []map[string]string{
				{
					"name":                 "OpenJDK21U-jdk_aarch64_mac_hotspot_21.0.13_2.tar.gz",
					"browser_download_url": "https://example.test/jdk.tar.gz",
				},
				{
					"name":                 "OpenJDK21U-jre_aarch64_mac_hotspot_21.0.13_2.tar.gz",
					"browser_download_url": "https://example.test/jre.tar.gz",
				},
			},
		})
	}))
	defer srv.Close()

	mgr := NewManager(t.TempDir())
	mgr.GitHubAPIBaseURL = srv.URL
	mgr.HTTPClient = srv.Client()

	got, err := mgr.resolveTemurinGitHubAssetURL(context.Background(), srv.Client(), 21, "mac", "aarch64", ".tar.gz")
	if err != nil {
		t.Fatalf("resolveTemurinGitHubAssetURL failed: %v", err)
	}
	if got != "https://example.test/jre.tar.gz" {
		t.Fatalf("expected JRE download URL, got %q", got)
	}
}

func TestRestrictJavaBinaryUsesOwnerOnlyPermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix file modes are not available on Windows")
	}

	path := t.TempDir() + string(os.PathSeparator) + "java"
	if err := os.WriteFile(path, []byte("java"), 0755); err != nil {
		t.Fatalf("failed to create test binary: %v", err)
	}

	if err := restrictJavaBinary(path); err != nil {
		t.Fatalf("restrictJavaBinary failed: %v", err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("failed to stat test binary: %v", err)
	}
	if got := info.Mode().Perm(); got != 0700 {
		t.Fatalf("expected permissions 0700, got %04o", got)
	}
}
