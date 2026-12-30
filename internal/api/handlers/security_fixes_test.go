package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"naviserver/internal/backup"
	"naviserver/internal/domain"
	"naviserver/internal/runner"
)

func TestHandleSetupRejectsShortPasswordAndConcurrentTOCTOU(t *testing.T) {
	handler, store := newTestAuthHandler(t)

	shortBody, _ := json.Marshal(RegisterRequest{Username: "owner", Password: "short"})
	shortReq := httptest.NewRequest(http.MethodPost, "/auth/setup", bytes.NewReader(shortBody))
	shortRec := httptest.NewRecorder()
	handler.HandleSetup(shortRec, shortReq)
	if shortRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for short password, got %d (%s)", shortRec.Code, shortRec.Body.String())
	}

	const workers = 6
	var succeeded atomic.Int32
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range workers {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			body, _ := json.Marshal(RegisterRequest{
				Username: "owner",
				Password: "strong-password-123",
			})
			req := httptest.NewRequest(http.MethodPost, "/auth/setup", bytes.NewReader(body))
			rec := httptest.NewRecorder()
			handler.HandleSetup(rec, req)
			if rec.Code == http.StatusOK {
				succeeded.Add(1)
			}
		}(i)
	}
	close(start)
	wg.Wait()

	if succeeded.Load() != 1 {
		t.Fatalf("expected exactly 1 setup request to succeed, got %d", succeeded.Load())
	}
	users, err := store.ListUsers()
	if err != nil || len(users) != 1 {
		t.Fatalf("expected 1 admin user after concurrent setup, got len=%d err=%v", len(users), err)
	}
}

func TestBackupHandlerUploadAndCancelRequirePermissions(t *testing.T) {
	srvHandler, store, _ := newTestServerHandler(t)
	_ = saveTestServer(t, store, "STOPPED")
	bkpMgr := backup.NewManager(srvHandler.Manager.ServersPath, t.TempDir(), store)
	bh := &BackupHandler{BaseHandler: &BaseHandler{
		Store:         store,
		BackupManager: bkpMgr,
	}}

	makeUploadReq := func(role, serverID string) *http.Request {
		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		fw, _ := mw.CreateFormFile("backup", "test.zip")
		_, _ = fw.Write([]byte("not-a-zip"))
		if serverID != "" {
			_ = mw.WriteField("serverId", serverID)
		}
		_ = mw.Close()
		req := httptest.NewRequest(http.MethodPost, "/backups/upload", &body)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		return req.WithContext(context.WithValue(req.Context(), domain.UserContextKey, map[string]string{
			"id":   "user-1",
			"role": role,
		}))
	}

	rec := httptest.NewRecorder()
	bh.HandleUploadBackup(rec, makeUploadReq("user", ""))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for non-admin unassigned backup upload, got %d", rec.Code)
	}

	// Register active backup job for srv-1 and test cancel authz
	progress := make(chan domain.ProgressEvent, 4)
	release := make(chan struct{})
	defer close(release)
	bkpMgr.StartBackupJobWith("srv-1", "job-1", progress, func(ctx context.Context, _ chan<- domain.ProgressEvent) error {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-release:
			return nil
		}
	})

	cancelReq := httptest.NewRequest(http.MethodDelete, "/backups/progress/job-1", nil)
	cancelReq.SetPathValue("id", "job-1")
	cancelReq = cancelReq.WithContext(context.WithValue(cancelReq.Context(), domain.UserContextKey, map[string]string{
		"id":   "user-1",
		"role": "user",
	}))
	cancelRec := httptest.NewRecorder()
	bh.HandleCancelBackup(cancelRec, cancelReq)
	if cancelRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 canceling another server's backup, got %d", cancelRec.Code)
	}

	if err := store.SetPermissions([]domain.Permission{{
		UserID:      "user-1",
		ServerID:    "srv-1",
		Permissions: []string{domain.PermBackupsManage},
	}}); err != nil {
		t.Fatal(err)
	}
	allowedCancelRec := httptest.NewRecorder()
	bh.HandleCancelBackup(allowedCancelRec, cancelReq)
	if allowedCancelRec.Code != http.StatusOK {
		t.Fatalf("expected 200 canceling permitted backup, got %d", allowedCancelRec.Code)
	}
}

func TestServerStatsRequireReadPermission(t *testing.T) {
	srvHandler, store, _ := newTestServerHandler(t)
	_ = saveTestServer(t, store, "STOPPED")
	_ = store.SaveServer(&domain.Server{ID: "srv-2", Name: "Second", FolderName: "second", Status: "STOPPED", CreatedAt: time.Now()})
	srvHandler.Supervisor = runner.NewSupervisor(store, nil, srvHandler.Manager.ServersPath)

	userCtx := map[string]string{"id": "user-1", "role": "user"}
	req := httptest.NewRequest(http.MethodGet, "/servers/srv-1/stats", nil)
	req.SetPathValue("id", "srv-1")
	req = req.WithContext(context.WithValue(req.Context(), domain.UserContextKey, userCtx))
	rec := httptest.NewRecorder()
	srvHandler.HandleGetServerStats(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for stats without permission, got %d", rec.Code)
	}

	if err := store.SetPermissions([]domain.Permission{{
		UserID:      "user-1",
		ServerID:    "srv-1",
		Permissions: []string{domain.PermConsoleRead},
	}}); err != nil {
		t.Fatal(err)
	}
	rec = httptest.NewRecorder()
	srvHandler.HandleGetServerStats(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for permitted server stats, got %d", rec.Code)
	}

	allReq := httptest.NewRequest(http.MethodGet, "/servers-stats", nil)
	allReq = allReq.WithContext(context.WithValue(allReq.Context(), domain.UserContextKey, userCtx))
	allRec := httptest.NewRecorder()
	srvHandler.HandleGetAllServerStats(allRec, allReq)
	if allRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for filtered server stats, got %d", allRec.Code)
	}
	var statsMap map[string]domain.ServerStats
	if err := json.NewDecoder(allRec.Body).Decode(&statsMap); err != nil {
		t.Fatal(err)
	}
	if _, ok := statsMap["srv-1"]; !ok {
		t.Fatal("expected permitted srv-1 in stats map")
	}
	if _, ok := statsMap["srv-2"]; ok {
		t.Fatal("unauthorized srv-2 leaked in stats map")
	}
}

func TestFileDownloadQuotesHeaderAndSaveRejectsOversizedBody(t *testing.T) {
	srvHandler, store, serversPath := newTestServerHandler(t)
	srv := saveTestServer(t, store, "STOPPED")
	root := filepath.Join(serversPath, srv.FolderName)
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "my config.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	fh := &FilesHandler{BaseHandler: srvHandler.BaseHandler}
	adminCtx := map[string]string{"id": "admin-1", "role": "admin"}

	dlReq := httptest.NewRequest(http.MethodGet, "/servers/srv-1/files/download?path=my%20config.txt", nil)
	dlReq.SetPathValue("id", srv.ID)
	dlReq = dlReq.WithContext(context.WithValue(dlReq.Context(), domain.UserContextKey, adminCtx))
	dlRec := httptest.NewRecorder()
	fh.HandleDownloadFile(dlRec, dlReq)
	if dlRec.Code != http.StatusOK {
		t.Fatalf("expected 200 download, got %d", dlRec.Code)
	}
	if got := dlRec.Header().Get("Content-Disposition"); got != `attachment; filename="my config.txt"` {
		t.Fatalf("unexpected Content-Disposition: %q", got)
	}

	oversized := bytes.NewReader(make([]byte, maxEditableFileBytes+1))
	saveReq := httptest.NewRequest(http.MethodPut, "/servers/srv-1/files/content?path=my%20config.txt", oversized)
	saveReq.SetPathValue("id", srv.ID)
	saveReq = saveReq.WithContext(context.WithValue(saveReq.Context(), domain.UserContextKey, adminCtx))
	saveRec := httptest.NewRecorder()
	fh.HandleSaveFileContent(saveRec, saveReq)
	if saveRec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413 for oversized save body, got %d", saveRec.Code)
	}
}

func TestPluginHandlerNilPluginsGuard(t *testing.T) {
	h := &PluginHandler{BaseHandler: &BaseHandler{}}
	for _, tc := range []struct {
		name   string
		method string
		path   string
		fn     func(http.ResponseWriter, *http.Request)
		want   int
	}{
		{"consent", http.MethodGet, "/plugins/p/consent-requirements", h.Consent, http.StatusServiceUnavailable},
		{"configuration", http.MethodGet, "/servers/s/configuration", h.Configuration, http.StatusServiceUnavailable},
		{"assets", http.MethodGet, "/plugin-assets/p/1.0.0/ui.html", h.Assets, http.StatusNotFound},
		{"operations", http.MethodPost, "/plugins/p/operations", h.Operations, http.StatusServiceUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(`{}`))
			req.SetPathValue("id", "p")
			rec := httptest.NewRecorder()
			tc.fn(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("expected %d, got %d", tc.want, rec.Code)
			}
		})
	}
}
