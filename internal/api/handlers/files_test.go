package handlers

import (
	"context"
	"io"
	"naviserver/internal/domain"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFileHandlersEnforceServerScopedPermissionBeforeAccess(t *testing.T) {
	serverHandler, store, serversPath := newTestServerHandler(t)
	allowed := saveTestServer(t, store, "STOPPED")
	other := &domain.Server{ID: "srv-2", Name: "Other", FolderName: "other-server", Status: "STOPPED", CreatedAt: time.Now()}
	if err := store.SaveServer(other); err != nil {
		t.Fatal(err)
	}
	for folder, file := range map[string][2]string{
		allowed.FolderName: {"secret.txt", "owner-visible"},
		other.FolderName:   {"secret.txt", "other-server-secret"},
	} {
		root := filepath.Join(serversPath, folder)
		if err := os.MkdirAll(root, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, file[0]), []byte(file[1]), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.CreateUser(&domain.User{ID: "limited", Username: "limited", Password: "hash", Role: "user"}); err != nil {
		t.Fatal(err)
	}
	if err := store.SetPermissions([]domain.Permission{{UserID: "limited", ServerID: allowed.ID, CanViewConsole: true}}); err != nil {
		t.Fatal(err)
	}
	handler := &FilesHandler{BaseHandler: serverHandler.BaseHandler}
	request := func(method, serverID, path string, body io.Reader, authenticated bool) *httptest.ResponseRecorder {
		t.Helper()
		target := "/servers/" + serverID + "/files/content?path=" + url.QueryEscape(path)
		req := httptest.NewRequest(method, target, body)
		req.SetPathValue("id", serverID)
		if authenticated {
			req = req.WithContext(context.WithValue(req.Context(), domain.UserContextKey, map[string]string{"id": "limited", "role": "user"}))
		}
		response := httptest.NewRecorder()
		if method == http.MethodGet {
			handler.HandleGetFileContent(response, req)
		} else {
			handler.HandleSaveFileContent(response, req)
		}
		return response
	}
	if response := request(http.MethodGet, allowed.ID, "secret.txt", nil, true); response.Code != http.StatusOK || response.Body.String() != "owner-visible" {
		t.Fatalf("scoped read failed: %d %q", response.Code, response.Body.String())
	}
	if response := request(http.MethodGet, other.ID, "secret.txt", nil, true); response.Code != http.StatusForbidden || strings.Contains(response.Body.String(), "other-server-secret") {
		t.Fatalf("cross-server read was not denied: %d %q", response.Code, response.Body.String())
	}
	if response := request(http.MethodPut, other.ID, "secret.txt", strings.NewReader("overwritten"), true); response.Code != http.StatusForbidden {
		t.Fatalf("cross-server write was not denied: %d %q", response.Code, response.Body.String())
	}
	if response := request(http.MethodGet, allowed.ID, "secret.txt", nil, false); response.Code != http.StatusForbidden {
		t.Fatalf("unauthenticated file read was not denied: %d %q", response.Code, response.Body.String())
	}
	contents, err := os.ReadFile(filepath.Join(serversPath, other.FolderName, "secret.txt"))
	if err != nil || string(contents) != "other-server-secret" {
		t.Fatalf("denied write modified the other server: %q %v", contents, err)
	}
}

func TestFileHandlersRequirePermissionAcrossEveryRoute(t *testing.T) {
	serverHandler, store, _ := newTestServerHandler(t)
	allowed := saveTestServer(t, store, "STOPPED")
	other := &domain.Server{ID: "srv-2", Name: "Other", FolderName: "other-server", Status: "STOPPED", CreatedAt: time.Now()}
	if err := store.SaveServer(other); err != nil {
		t.Fatal(err)
	}
	if err := store.CreateUser(&domain.User{ID: "limited", Username: "limited", Password: "hash", Role: "user"}); err != nil {
		t.Fatal(err)
	}
	if err := store.SetPermissions([]domain.Permission{{UserID: "limited", ServerID: allowed.ID, CanViewConsole: true}}); err != nil {
		t.Fatal(err)
	}
	handler := &FilesHandler{BaseHandler: serverHandler.BaseHandler}
	tests := []struct {
		name, method, target, body string
		serve                      func(http.ResponseWriter, *http.Request)
	}{
		{"list", http.MethodGet, "/servers/srv-2/files?path=%2F", "", handler.HandleListFiles},
		{"read", http.MethodGet, "/servers/srv-2/files/content?path=secret.txt", "", handler.HandleGetFileContent},
		{"write", http.MethodPut, "/servers/srv-2/files/content?path=secret.txt", "overwritten", handler.HandleSaveFileContent},
		{"create directory", http.MethodPost, "/servers/srv-2/files/directory", `{"path":"new"}`, handler.HandleCreateDirectory},
		{"delete", http.MethodDelete, "/servers/srv-2/files?path=secret.txt", "", handler.HandleDeleteFile},
		{"download", http.MethodGet, "/servers/srv-2/files/download?path=secret.txt", "", handler.HandleDownloadFile},
		{"upload", http.MethodPost, "/servers/srv-2/files/upload?path=%2F", "", handler.HandleUploadFile},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, tt.target, strings.NewReader(tt.body))
			req.SetPathValue("id", other.ID)
			req = req.WithContext(context.WithValue(req.Context(), domain.UserContextKey, map[string]string{"id": "limited", "role": "user"}))
			response := httptest.NewRecorder()
			tt.serve(response, req)
			if response.Code != http.StatusForbidden {
				t.Fatalf("cross-server route was not denied: %d %q", response.Code, response.Body.String())
			}
		})
	}
}
