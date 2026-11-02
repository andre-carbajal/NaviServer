package cmd

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"naviserver/pkg/sdk"
)

func TestCLIServerStartKeepsExistingAPIRoute(t *testing.T) {
	oldClient, oldOutput := Client, outputFormat
	t.Cleanup(func() {
		Client, outputFormat = oldClient, oldOutput
	})
	outputFormat = "table"
	var method, path, clientHeader, tokenHeader string
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, path = r.Method, r.URL.Path
		clientHeader = r.Header.Get("X-NaviServer-Client")
		tokenHeader = r.Header.Get("X-NaviServer-CLI-Token")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"started"}`))
	}))
	defer api.Close()
	Client = sdk.NewClient(api.URL, "fixture-cli-token")

	if err := handleStartServer("java-1"); err != nil {
		t.Fatal(err)
	}
	if method != http.MethodPost || path != "/servers/java-1/start" || clientHeader != "CLI" || tokenHeader != "fixture-cli-token" {
		t.Fatalf("CLI start request = %s %s client=%q token=%q", method, path, clientHeader, tokenHeader)
	}
}
