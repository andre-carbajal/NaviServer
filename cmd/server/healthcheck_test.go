package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestRunHealthcheckUsesEnvPortAndStatus(t *testing.T) {
	healthy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/health" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer healthy.Close()

	u, err := url.Parse(healthy.URL)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("NAVISERVER_PORT", u.Port())
	if err := runHealthcheck(); err != nil {
		t.Fatalf("expected healthy server to pass healthcheck, got %v", err)
	}

	unhealthy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer unhealthy.Close()
	u2, _ := url.Parse(unhealthy.URL)
	t.Setenv("NAVISERVER_PORT", u2.Port())
	if err := runHealthcheck(); err == nil {
		t.Fatal("expected 503 health response to fail healthcheck")
	}
}
