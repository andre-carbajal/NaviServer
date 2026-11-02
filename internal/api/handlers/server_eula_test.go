package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"naviserver/internal/domain"
	"naviserver/internal/runner"
	"naviserver/internal/server"
	"naviserver/internal/storage"
)

func newEULATestHandler(t *testing.T) (*ServerHandler, string) {
	t.Helper()
	root := t.TempDir()
	servers := filepath.Join(root, "servers")
	serverDir := filepath.Join(servers, "java-one")
	if err := os.MkdirAll(serverDir, 0o700); err != nil {
		t.Fatal(err)
	}
	store, err := storage.NewGormStore(filepath.Join(root, "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err = store.SaveServer(&domain.Server{ID: "java-one", Name: "Java", FolderName: "java-one", PluginID: "minecraft-java", TypeID: "minecraft-java", Loader: "paper", Status: "STOPPED", CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(serverDir, "eula.txt"), []byte("eula=false\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	manager := server.NewManager(servers, store, nil)
	supervisor := runner.NewSupervisor(store, nil, nil, servers)
	return &ServerHandler{BaseHandler: &BaseHandler{Manager: manager, Supervisor: supervisor, Store: store}}, serverDir
}

func requestAs(handler http.HandlerFunc, user map[string]string, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.SetPathValue("id", "java-one")
	req = req.WithContext(context.WithValue(req.Context(), domain.UserContextKey, user))
	response := httptest.NewRecorder()
	handler(response, req)
	return response
}

func TestStartRequiresEULAAndReturnsConsentCode(t *testing.T) {
	handler, _ := newEULATestHandler(t)
	response := requestAs(handler.HandleStartServer, map[string]string{"id": "admin", "role": "admin"}, "/servers/java-one/start", "")
	if response.Code != http.StatusConflict || !strings.Contains(response.Body.String(), `"code":"java_eula_required"`) {
		t.Fatalf("expected explicit EULA conflict, got %d %s", response.Code, response.Body.String())
	}
}

func TestPublicLinkCannotBypassPendingJavaEULA(t *testing.T) {
	for _, linkAction := range []string{"start", "control"} {
		t.Run(linkAction, func(t *testing.T) {
			handler, serverDir := newEULATestHandler(t)
			token := "pending-eula-" + linkAction
			if err := handler.Store.CreatePublicLink(&domain.PublicLink{Token: token, ServerID: "java-one", Action: linkAction}); err != nil {
				t.Fatal(err)
			}
			links := &LinksHandler{BaseHandler: handler.BaseHandler}
			request := httptest.NewRequest(http.MethodPost, "/public-links/"+token+"/access", strings.NewReader(`{"action":"start"}`))
			request.SetPathValue("token", token)
			response := httptest.NewRecorder()
			links.HandleAccessPublicLink(response, request)
			if response.Code != http.StatusConflict || !strings.Contains(response.Body.String(), "EULA is not accepted") {
				t.Fatalf("public link did not fail closed for pending EULA: %d %s", response.Code, response.Body.String())
			}
			content, err := os.ReadFile(filepath.Join(serverDir, "eula.txt"))
			if err != nil || string(content) != "eula=false\n" || handler.Supervisor.IsRunning("java-one") {
				t.Fatalf("public link changed consent or launched Java: content=%q running=%v err=%v", content, handler.Supervisor.IsRunning("java-one"), err)
			}
		})
	}
}

func TestAcceptJavaEULARequiresConsolePermissionAndStoresActor(t *testing.T) {
	handler, serverDir := newEULATestHandler(t)
	if err := handler.Store.SetPermissions([]domain.Permission{
		{UserID: "console-user", ServerID: "java-one", CanViewConsole: true},
		{UserID: "power-only", ServerID: "java-one", CanControlPower: true},
	}); err != nil {
		t.Fatal(err)
	}
	denied := requestAs(handler.HandleAcceptJavaEULA, map[string]string{"id": "viewer", "role": "user"}, "/servers/java-one/eula", `{"accepted":true}`)
	if denied.Code != http.StatusForbidden {
		t.Fatalf("expected console permission requirement, got %d %s", denied.Code, denied.Body.String())
	}
	if deniedPower := requestAs(handler.HandleAcceptJavaEULA, map[string]string{"id": "power-only", "role": "user"}, "/servers/java-one/eula", `{"accepted":true}`); deniedPower.Code != http.StatusForbidden {
		t.Fatalf("power-only user must not accept terms without console permission: %d %s", deniedPower.Code, deniedPower.Body.String())
	}
	content, err := os.ReadFile(filepath.Join(serverDir, "eula.txt"))
	if err != nil || string(content) != "eula=false\n" {
		t.Fatalf("denied request changed eula.txt: content=%q err=%v", content, err)
	}

	accepted := requestAs(handler.HandleAcceptJavaEULA, map[string]string{"id": "console-user", "role": "user"}, "/servers/java-one/eula", `{"accepted":true}`)
	if accepted.Code != http.StatusOK {
		t.Fatalf("acceptance failed: %d %s", accepted.Code, accepted.Body.String())
	}
	content, err = os.ReadFile(filepath.Join(serverDir, "eula.txt"))
	if err != nil || !strings.Contains(string(content), "eula=true") {
		t.Fatalf("eula.txt was not updated: content=%q err=%v", content, err)
	}
	serverRecord, err := handler.Store.GetServerByID("java-one")
	if err != nil {
		t.Fatal(err)
	}
	var receipts []map[string]string
	if err = json.Unmarshal(serverRecord.Consent, &receipts); err != nil {
		t.Fatal(err)
	}
	if len(receipts) != 1 || receipts[0]["userId"] != "console-user" || receipts[0]["id"] != server.JavaEULAConsentID {
		t.Fatalf("acceptance actor was not recorded: %+v", receipts)
	}
}
