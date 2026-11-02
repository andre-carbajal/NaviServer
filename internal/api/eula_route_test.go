package api

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"naviserver/internal/config"
	"naviserver/internal/domain"
	"naviserver/internal/runner"
	"naviserver/internal/server"
	"naviserver/internal/storage"
	"naviserver/internal/ws"
	"naviserver/pkg/sdk"
)

func TestJavaEULARouteIsAuthenticatedAndCLIStartFailsClosed(t *testing.T) {
	root := t.TempDir()
	serversPath := filepath.Join(root, "servers")
	serverDir := filepath.Join(serversPath, "java-one")
	if err := os.MkdirAll(serverDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(serverDir, "eula.txt"), []byte("eula=false\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := storage.NewGormStore(filepath.Join(root, "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err = store.SaveServer(&domain.Server{
		ID: "java-one", Name: "Java", FolderName: "java-one", PluginID: "minecraft-java", TypeID: "minecraft-java",
		Loader: "paper", Status: "STOPPED", CreatedAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	if err = store.SetPermissions([]domain.Permission{
		{UserID: "console-user", ServerID: "java-one", CanViewConsole: true},
		{UserID: "power-only", ServerID: "java-one", CanControlPower: true},
	}); err != nil {
		t.Fatal(err)
	}
	manager := server.NewManager(serversPath, store, nil)
	supervisor := runner.NewSupervisor(store, nil, ws.NewHubManager(8), serversPath)
	apiServer := NewAPIServer(manager, supervisor, store, ws.NewHubManager(8), nil, nil, nil, &config.Config{
		JWTSecret: "test-jwt-secret",
		CLIToken:  "test-cli-token",
	})
	router := apiServer.CreateHTTPServer(":0").Handler
	httpServer := httptest.NewServer(router)
	t.Cleanup(httpServer.Close)

	if err := sdk.NewClient(httpServer.URL, "test-cli-token").StartServer("java-one"); err == nil || !strings.Contains(err.Error(), "java_eula_required") {
		t.Fatalf("non-interactive CLI start did not receive an actionable refusal: %v", err)
	}
	content, err := os.ReadFile(filepath.Join(serverDir, "eula.txt"))
	if err != nil || string(content) != "eula=false\n" || supervisor.IsRunning("java-one") {
		t.Fatalf("CLI start changed the EULA or launched Java: content=%q running=%v err=%v", content, supervisor.IsRunning("java-one"), err)
	}

	request := httptest.NewRequest(http.MethodPost, "/servers/java-one/eula", strings.NewReader(`{"accepted":true}`))
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated EULA acceptance status = %d, want 401", response.Code)
	}

	userToken := func(userID string) string {
		t.Helper()
		token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
			"user_id": userID,
			"role":    "user",
			"exp":     time.Now().Add(time.Hour).Unix(),
		})
		signed, err := token.SignedString([]byte("test-jwt-secret"))
		if err != nil {
			t.Fatal(err)
		}
		return signed
	}
	request = httptest.NewRequest(http.MethodPost, "/servers/java-one/eula", strings.NewReader(`{"accepted":true}`))
	request.Header.Set("Authorization", "Bearer "+userToken("power-only"))
	response = httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("power-only EULA acceptance status = %d, want 403: %s", response.Code, response.Body.String())
	}

	request = httptest.NewRequest(http.MethodPost, "/servers/java-one/eula", strings.NewReader(`{"accepted":true}`))
	request.Header.Set("Authorization", "Bearer "+userToken("console-user"))
	response = httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("authenticated acceptance status = %d: %s", response.Code, response.Body.String())
	}
	content, err = os.ReadFile(filepath.Join(serverDir, "eula.txt"))
	if err != nil || string(content) != "eula=true\n" {
		t.Fatalf("authenticated acceptance did not update eula.txt: content=%q err=%v", content, err)
	}
	record, err := store.GetServerByID("java-one")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(record.Consent), `"userId":"console-user"`) {
		t.Fatalf("EULA receipt did not record the authenticated actor: %s", record.Consent)
	}
}
