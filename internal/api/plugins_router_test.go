package api

import (
	"github.com/golang-jwt/jwt/v5"
	"naviserver/internal/config"
	"naviserver/internal/domain"
	"naviserver/internal/plugins"
	"naviserver/internal/server"
	"naviserver/internal/storage"
	"naviserver/internal/ws"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPluginManagementRoutesRequireAdmin(t *testing.T) {
	store, err := storage.NewGormStore(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	manager := server.NewManager(t.TempDir(), store)
	manager.Plugins, err = plugins.NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	api := NewAPIServer(manager, nil, store, ws.NewHubManager(10), nil, nil, &config.Config{JWTSecret: "test-secret"})
	handler := api.CreateHTTPServer(":0").Handler
	routes := []string{"GET /plugins", "GET /plugins/official", "GET /plugins/updates", "POST /plugins/updates/check", "POST /plugins", "DELETE /plugins/example", "POST /plugins/example/update", "PUT /plugins/example/policy", "GET /plugins/example/configuration", "PUT /plugins/example/configuration", "GET /plugins/github-credentials", "PUT /plugins/github-credentials", "DELETE /plugins/github-credentials", "GET /settings/plugin-updates", "PUT /settings/plugin-updates", "GET /recipes", "POST /recipes", "GET /recipes/example/1.0.0/terms?digest=bad"}
	for _, route := range routes {
		parts := strings.SplitN(route, " ", 2)
		for _, role := range []string{"", "user"} {
			request := httptest.NewRequest(parts[0], parts[1], strings.NewReader(`{}`))
			request.Header.Set("Accept", "application/json")
			if role != "" {
				token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"user_id": "user", "role": role, "exp": time.Now().Add(time.Hour).Unix()})
				signed, _ := token.SignedString([]byte("test-secret"))
				request.Header.Set("Authorization", "Bearer "+signed)
			}
			response := httptest.NewRecorder()
			handler.ServeHTTP(response, request)
			want := http.StatusForbidden
			if role == "" {
				want = http.StatusUnauthorized
			}
			if response.Code != want {
				t.Errorf("%s role %q status%d want%d", route, role, response.Code, want)
			}
		}
	}
	request := httptest.NewRequest("GET", "/plugins", nil)
	request.Header.Set("Accept", "application/json")
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"user_id": "admin", "role": "admin", "exp": time.Now().Add(time.Hour).Unix()})
	signed, _ := token.SignedString([]byte("test-secret"))
	request.Header.Set("Authorization", "Bearer "+signed)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != 200 || strings.TrimSpace(response.Body.String()) != "[]" {
		t.Fatalf("admin inventory status%d body%s", response.Code, response.Body.String())
	}
}

func TestRecipeSurfacesRejectPublicLinkAndNonAdminAccess(t *testing.T) {
	store, err := storage.NewGormStore(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.CreatePublicLink(&domain.PublicLink{Token: "public-link-token", ServerID: "server", Action: "control"}); err != nil {
		t.Fatal(err)
	}
	manager := server.NewManager(t.TempDir(), store)
	manager.Plugins, err = plugins.NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	api := NewAPIServer(manager, nil, store, ws.NewHubManager(10), nil, nil, &config.Config{JWTSecret: "test-secret"})
	handler := api.CreateHTTPServer(":0").Handler

	for _, path := range []string{
		"/plugins/example/operations?token=public-link-token",
		"/ws/servers/server/console?token=public-link-token",
	} {
		method := http.MethodPost
		if strings.HasPrefix(path, "/ws/") {
			method = http.MethodGet
		}
		request := httptest.NewRequest(method, path, strings.NewReader(`{}`))
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusUnauthorized {
			t.Errorf("public link was accepted for %s: got %d", path, response.Code)
		}
	}

	request := httptest.NewRequest(http.MethodGet, "/servers/server/configuration", nil)
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"user_id": "user", "role": "user", "exp": time.Now().Add(time.Hour).Unix()})
	signed, err := token.SignedString([]byte("test-secret"))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+signed)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("non-admin could read plugin configuration: got %d", response.Code)
	}
}
