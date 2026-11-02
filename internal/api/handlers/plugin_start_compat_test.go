package handlers

import (
	"context"
	"naviserver/internal/domain"
	"naviserver/internal/plugins"
	"naviserver/internal/runner"
	"naviserver/internal/storage"
	"naviserver/internal/ws"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestJavaStartAPIAndPublicLinkFailClosedWhenAdapterMissing(t *testing.T) {
	root := t.TempDir()
	store, err := storage.NewGormStore(filepath.Join(root, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	serversPath := filepath.Join(root, "servers")
	serverDir := filepath.Join(serversPath, "legacy-java")
	if err := os.MkdirAll(serverDir, 0700); err != nil {
		t.Fatal(err)
	}
	worldPath := filepath.Join(serverDir, "world.dat")
	if err := os.WriteFile(worldPath, []byte("existing world"), 0600); err != nil {
		t.Fatal(err)
	}
	record := &domain.Server{ID: "legacy-java", Name: "Legacy Java", FolderName: "legacy-java", PluginID: "minecraft-java", TypeID: "minecraft-java", Version: "1.21.1", Loader: "vanilla", RAM: 2048, Port: 25565, Status: "STOPPED", CreatedAt: time.Now()}
	if err := store.SaveServer(record); err != nil {
		t.Fatal(err)
	}
	if err := store.CreatePublicLink(&domain.PublicLink{Token: "java-start-link", ServerID: record.ID, Action: "start"}); err != nil {
		t.Fatal(err)
	}
	platform, err := plugins.NewManager(filepath.Join(root, "plugins"))
	if err != nil {
		t.Fatal(err)
	}
	supervisor := runner.NewSupervisor(store, nil, ws.NewHubManager(8), serversPath)
	supervisor.Plugins = platform
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = supervisor.Shutdown(ctx)
	})
	base := &BaseHandler{Store: store, Supervisor: supervisor}

	api := &ServerHandler{BaseHandler: base}
	apiRequest := httptest.NewRequest(http.MethodPost, "/servers/legacy-java/start", nil)
	apiRequest.SetPathValue("id", record.ID)
	apiRequest = apiRequest.WithContext(context.WithValue(apiRequest.Context(), domain.UserContextKey, map[string]string{"id": "admin", "role": "admin"}))
	apiResponse := httptest.NewRecorder()
	api.HandleStartServer(apiResponse, apiRequest)
	if apiResponse.Code != http.StatusBadRequest {
		t.Fatalf("API start status %d: %s", apiResponse.Code, apiResponse.Body.String())
	}

	links := &LinksHandler{BaseHandler: base}
	linkRequest := httptest.NewRequest(http.MethodPost, "/public/java-start-link", strings.NewReader(`{"action":"start"}`))
	linkRequest.SetPathValue("token", "java-start-link")
	linkResponse := httptest.NewRecorder()
	links.HandleAccessPublicLink(linkResponse, linkRequest)
	if linkResponse.Code != http.StatusInternalServerError {
		t.Fatalf("public-link start status %d: %s", linkResponse.Code, linkResponse.Body.String())
	}
	if supervisor.IsRunning(record.ID) {
		t.Fatal("missing adapter unexpectedly launched a Java process")
	}
	world, err := os.ReadFile(worldPath)
	if err != nil || string(world) != "existing world" {
		t.Fatalf("failed start changed existing world: %q (%v)", world, err)
	}
}
