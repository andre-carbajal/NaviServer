package storage

import (
	"path/filepath"
	"testing"
	"time"

	"naviserver/internal/domain"
)

func TestSetPermissionsMultiUserAndCascadeDeletes(t *testing.T) {
	store, err := NewGormStore(filepath.Join(t.TempDir(), "cascade.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })

	// Create two users and two servers
	for _, u := range []*domain.User{
		{ID: "u1", Username: "alice", Password: "h", Role: "user"},
		{ID: "u2", Username: "bob", Password: "h", Role: "user"},
	} {
		if err := store.CreateUser(u); err != nil {
			t.Fatal(err)
		}
	}
	for _, s := range []*domain.Server{
		{ID: "s1", Name: "One", FolderName: "one", Status: "STOPPED", CreatedAt: time.Now()},
		{ID: "s2", Name: "Two", FolderName: "two", Status: "STOPPED", CreatedAt: time.Now()},
	} {
		if err := store.SaveServer(s); err != nil {
			t.Fatal(err)
		}
	}

	// Set initial permissions for both users, then update both via multi-user SetPermissions
	if err := store.SetPermissions([]domain.Permission{
		{UserID: "u1", ServerID: "s1", Permissions: []string{domain.PermConsoleRead}},
		{UserID: "u2", ServerID: "s2", Permissions: []string{domain.PermConsoleRead}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.SetPermissions([]domain.Permission{
		{UserID: "u1", ServerID: "s2", Permissions: []string{domain.PermFilesRead}},
		{UserID: "u2", ServerID: "s1", Permissions: []string{domain.PermBackupsRead}},
	}); err != nil {
		t.Fatal(err)
	}

	p1, _ := store.GetPermissions("u1")
	p2, _ := store.GetPermissions("u2")
	if len(p1) != 1 || p1[0].ServerID != "s2" {
		t.Fatalf("expected u1 old permission replaced with s2, got %+v", p1)
	}
	if len(p2) != 1 || p2[0].ServerID != "s1" {
		t.Fatalf("expected u2 old permission replaced with s1, got %+v", p2)
	}

	// Attach SSH key to u1 and delete u1
	if err := store.CreateUserSSHKey(&domain.UserSSHKey{
		ID: "k1", UserID: "u1", Name: "laptop", PublicKey: "ssh-ed25519 AAAA", Fingerprint: "SHA256:abc", CreatedAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.DeleteUser("u1"); err != nil {
		t.Fatal(err)
	}
	if keys, err := store.ListUserSSHKeys("u1"); err != nil || len(keys) != 0 {
		t.Fatalf("expected SSH keys deleted on DeleteUser, got len=%d err=%v", len(keys), err)
	}

	// Attach public link, schedule, webhook to s1 and delete s1
	if err := store.CreatePublicLink(&domain.PublicLink{Token: "tok-1", ServerID: "s1", Action: "view"}); err != nil {
		t.Fatal(err)
	}
	if err := store.CreateSchedule(&domain.Schedule{
		ID: "sch-1", ServerID: "s1", Name: "S", CronExpression: "@daily", Enabled: true,
		Tasks: []domain.ScheduleTask{{Action: domain.ScheduleActionSendCommand, Payload: "say hi"}},
	}); err != nil {
		t.Fatal(err)
	}
	sid := "s1"
	if err := store.CreateWebhook(&domain.Webhook{
		ID: "wh-1", ServerID: &sid, Name: "W", URL: "https://hooks.example.com/x", Format: "json", Events: []string{domain.WebhookEventServerStarted}, Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}

	if err := store.DeleteServer("s1"); err != nil {
		t.Fatal(err)
	}
	if link, _ := store.GetPublicLink("tok-1"); link != nil {
		t.Fatal("expected public link deleted with server")
	}
	if scheds, _ := store.ListSchedulesByServer("s1"); len(scheds) != 0 {
		t.Fatalf("expected schedules deleted with server, got %d", len(scheds))
	}
	if hooks, _ := store.ListWebhooks(&sid); len(hooks) != 0 {
		t.Fatalf("expected webhooks deleted with server, got %d", len(hooks))
	}
	if remP2, _ := store.GetPermissions("u2"); len(remP2) != 0 {
		t.Fatalf("expected server permissions deleted with server, got %+v", remP2)
	}
}
