package sftp

import (
	"crypto/ed25519"
	"crypto/rand"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"naviserver/internal/audit"
	"naviserver/internal/domain"
	"naviserver/internal/storage"

	pkgsftp "github.com/pkg/sftp"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/crypto/ssh"
)

func generateTestSSHKey(t *testing.T) (ssh.Signer, string, string) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate ed25519 key: %v", err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatalf("new signer: %v", err)
	}
	sshPub, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatalf("new public key: %v", err)
	}
	authKey := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(sshPub)))
	return signer, authKey, ssh.FingerprintSHA256(sshPub)
}

func setupSFTPTestEnv(t *testing.T) (*Server, *storage.GormStore, string, string) {
	t.Helper()
	root := t.TempDir()
	serversDir := filepath.Join(root, "servers")
	configDir := filepath.Join(root, "config")
	srvRoot := filepath.Join(serversDir, "alpha")
	if err := os.MkdirAll(srvRoot, 0o755); err != nil {
		t.Fatal(err)
	}

	store, err := storage.NewGormStore(filepath.Join(root, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })

	srv := &domain.Server{
		ID:         "srv-1",
		Name:       "Alpha",
		FolderName: "alpha",
		Version:    "1.21.1",
		Port:       25565,
		Status:     "STOPPED",
		CreatedAt:  time.Now().UTC(),
	}
	if err := store.SaveServer(srv); err != nil {
		t.Fatal(err)
	}

	pwHash, err := bcrypt.GenerateFromPassword([]byte("secretpass"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}

	users := []*domain.User{
		{ID: "u-admin", Username: "admin", Password: string(pwHash), Role: "admin"},
		{ID: "u-ro", Username: "reader", Password: string(pwHash), Role: "user"},
		{ID: "u-rw", Username: "writer", Password: string(pwHash), Role: "user"},
		{ID: "u-none", Username: "nobody", Password: string(pwHash), Role: "user"},
	}
	for _, u := range users {
		if err := store.CreateUser(u); err != nil {
			t.Fatal(err)
		}
	}

	if err := store.SetPermissions([]domain.Permission{
		{UserID: "u-ro", ServerID: "srv-1", Permissions: []string{domain.PermFilesRead}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.SetPermissions([]domain.Permission{
		{UserID: "u-rw", ServerID: "srv-1", Permissions: []string{domain.PermFilesRead, domain.PermFilesWrite}},
	}); err != nil {
		t.Fatal(err)
	}

	auditLogger := audit.NewLogger(store, false)
	sftpSrv, err := NewServer(store, serversDir, configDir, auditLogger)
	if err != nil {
		t.Fatal(err)
	}
	if err := sftpSrv.Start("127.0.0.1", 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sftpSrv.Stop() })

	return sftpSrv, store, srvRoot, configDir
}

func TestHostKeyPersistenceAndPermissions(t *testing.T) {
	dir := t.TempDir()
	signer1, fp1, err := LoadOrGenerateHostKey(dir)
	if err != nil {
		t.Fatalf("first LoadOrGenerateHostKey: %v", err)
	}
	if signer1 == nil || !strings.HasPrefix(fp1, "SHA256:") {
		t.Fatalf("unexpected fingerprint: %q", fp1)
	}

	keyPath := filepath.Join(dir, HostKeyFileName)
	info, err := os.Stat(keyPath)
	if err != nil {
		t.Fatalf("stat host key: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("expected 0600 perms, got %o", info.Mode().Perm())
	}

	signer2, fp2, err := LoadOrGenerateHostKey(dir)
	if err != nil {
		t.Fatalf("second LoadOrGenerateHostKey: %v", err)
	}
	if fp1 != fp2 {
		t.Fatalf("expected identical fingerprint on reload, got %s vs %s", fp1, fp2)
	}
	if string(signer1.PublicKey().Marshal()) != string(signer2.PublicKey().Marshal()) {
		t.Fatalf("expected identical host key on reload")
	}
}

func TestSFTPAuthPasswordAndSSHKey(t *testing.T) {
	sftpSrv, store, srvRoot, _ := setupSFTPTestEnv(t)
	if err := os.WriteFile(filepath.Join(srvRoot, "hello.txt"), []byte("hello-world"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 1. Wrong password fails and records sftp.login_failed.
	_, err := ssh.Dial("tcp", sftpSrv.Addr(), &ssh.ClientConfig{
		User:            "admin.srv-1",
		Auth:            []ssh.AuthMethod{ssh.Password("wrongpass")},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         3 * time.Second,
	})
	if err == nil {
		t.Fatal("expected wrong password to fail")
	}

	// 2. User without files.read fails.
	_, err = ssh.Dial("tcp", sftpSrv.Addr(), &ssh.ClientConfig{
		User:            "nobody.srv-1",
		Auth:            []ssh.AuthMethod{ssh.Password("secretpass")},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         3 * time.Second,
	})
	if err == nil {
		t.Fatal("expected user without files.read to fail auth")
	}

	// 3. Valid password succeeds.
	sshClient, err := ssh.Dial("tcp", sftpSrv.Addr(), &ssh.ClientConfig{
		User:            "admin.srv-1",
		Auth:            []ssh.AuthMethod{ssh.Password("secretpass")},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         3 * time.Second,
	})
	if err != nil {
		t.Fatalf("password auth failed: %v", err)
	}
	_ = sshClient.Close()

	// 4. SSH public key authentication succeeds and updates last_used_at.
	signer, pubKeyStr, fp := generateTestSSHKey(t)
	unregisteredSigner, _, _ := generateTestSSHKey(t)

	sshKey := &domain.UserSSHKey{
		ID:          "key-1",
		UserID:      "u-rw",
		Name:        "dev-laptop",
		PublicKey:   pubKeyStr,
		Fingerprint: fp,
		CreatedAt:   time.Now().UTC(),
	}
	if err := store.CreateUserSSHKey(sshKey); err != nil {
		t.Fatal(err)
	}

	// Unregistered key must fail.
	_, err = ssh.Dial("tcp", sftpSrv.Addr(), &ssh.ClientConfig{
		User:            "writer.srv-1",
		Auth:            []ssh.AuthMethod{ssh.PublicKeys(unregisteredSigner)},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         3 * time.Second,
	})
	if err == nil {
		t.Fatal("expected unregistered ssh key to fail")
	}

	// Registered key must succeed.
	keyClient, err := ssh.Dial("tcp", sftpSrv.Addr(), &ssh.ClientConfig{
		User:            "writer.srv-1",
		Auth:            []ssh.AuthMethod{ssh.PublicKeys(signer)},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         3 * time.Second,
	})
	if err != nil {
		t.Fatalf("public key auth failed: %v", err)
	}
	defer func() { _ = keyClient.Close() }()

	updatedKey, err := store.GetUserSSHKeyByID("key-1")
	if err != nil || updatedKey == nil || updatedKey.LastUsedAt == nil {
		t.Fatalf("expected ssh key last_used_at to be updated, got %+v (err=%v)", updatedKey, err)
	}

	// Verify audit logs contain both sftp.login and sftp.login_failed.
	loginLogs, _, err := store.ListActivityLogs(audit.Filter{Action: "sftp.login", ServerID: "srv-1"})
	if err != nil || len(loginLogs) < 2 {
		t.Fatalf("expected at least 2 sftp.login audit logs, got %d (err=%v)", len(loginLogs), err)
	}
	failedLogs, _, err := store.ListActivityLogs(audit.Filter{Action: "sftp.login_failed", ServerID: "srv-1"})
	if err != nil || len(failedLogs) < 2 {
		t.Fatalf("expected at least 2 sftp.login_failed audit logs, got %d (err=%v)", len(failedLogs), err)
	}
}

func TestSFTPRBACReadOnlyVsReadWrite(t *testing.T) {
	sftpSrv, store, srvRoot, _ := setupSFTPTestEnv(t)
	if err := os.WriteFile(filepath.Join(srvRoot, "readme.txt"), []byte("read-me"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Connect as read-only user (files.read only).
	roSSH, err := ssh.Dial("tcp", sftpSrv.Addr(), &ssh.ClientConfig{
		User:            "reader.srv-1",
		Auth:            []ssh.AuthMethod{ssh.Password("secretpass")},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         3 * time.Second,
	})
	if err != nil {
		t.Fatalf("reader dial failed: %v", err)
	}
	defer func() { _ = roSSH.Close() }()

	roClient, err := pkgsftp.NewClient(roSSH)
	if err != nil {
		t.Fatalf("reader sftp client failed: %v", err)
	}
	defer func() { _ = roClient.Close() }()

	// Read-only user CAN list and read.
	entries, err := roClient.ReadDir("/")
	if err != nil || len(entries) != 1 || entries[0].Name() != "readme.txt" {
		t.Fatalf("expected readme.txt in root dir, got entries=%v err=%v", entries, err)
	}
	f, err := roClient.Open("/readme.txt")
	if err != nil {
		t.Fatalf("reader open failed: %v", err)
	}
	data, _ := io.ReadAll(f)
	_ = f.Close()
	if string(data) != "read-me" {
		t.Fatalf("unexpected file contents: %q", string(data))
	}

	// Read-only user MUST be blocked on write, mkdir, rename, remove, setstat.
	if _, err := roClient.Create("/blocked.txt"); err == nil {
		t.Fatal("expected read-only user to be blocked on file create")
	}
	if err := roClient.Mkdir("/blocked-dir"); err == nil {
		t.Fatal("expected read-only user to be blocked on mkdir")
	}
	if err := roClient.Rename("/readme.txt", "/renamed.txt"); err == nil {
		t.Fatal("expected read-only user to be blocked on rename")
	}
	if err := roClient.Remove("/readme.txt"); err == nil {
		t.Fatal("expected read-only user to be blocked on remove")
	}
	if err := roClient.Chmod("/readme.txt", 0o600); err == nil {
		t.Fatal("expected read-only user to be blocked on setstat/chmod")
	}

	// Connect as read-write user (files.read + files.write).
	rwSSH, err := ssh.Dial("tcp", sftpSrv.Addr(), &ssh.ClientConfig{
		User:            "writer.srv-1",
		Auth:            []ssh.AuthMethod{ssh.Password("secretpass")},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         3 * time.Second,
	})
	if err != nil {
		t.Fatalf("writer dial failed: %v", err)
	}
	defer func() { _ = rwSSH.Close() }()

	rwClient, err := pkgsftp.NewClient(rwSSH)
	if err != nil {
		t.Fatalf("writer sftp client failed: %v", err)
	}
	defer func() { _ = rwClient.Close() }()

	if err := rwClient.Mkdir("/configs"); err != nil {
		t.Fatalf("writer mkdir failed: %v", err)
	}
	wf, err := rwClient.Create("/configs/server.properties")
	if err != nil {
		t.Fatalf("writer create failed: %v", err)
	}
	if _, err := wf.Write([]byte("motd=NaviServer\n")); err != nil {
		t.Fatalf("writer write failed: %v", err)
	}
	_ = wf.Close()

	if err := rwClient.Rename("/configs/server.properties", "/configs/server.props"); err != nil {
		t.Fatalf("writer rename failed: %v", err)
	}
	if err := rwClient.Chmod("/configs/server.props", 0o640); err != nil {
		t.Fatalf("writer chmod failed: %v", err)
	}
	if err := rwClient.Remove("/configs/server.props"); err != nil {
		t.Fatalf("writer remove failed: %v", err)
	}

	// Check audit logs for file write, rename, delete.
	for _, action := range []string{"sftp.file_write", "sftp.file_rename", "sftp.file_delete"} {
		logs, _, err := store.ListActivityLogs(audit.Filter{Action: action, ServerID: "srv-1"})
		if err != nil || len(logs) == 0 {
			t.Fatalf("expected audit log for %s, got count=%d err=%v", action, len(logs), err)
		}
	}
}

func TestSFTPChrootTraversalAndSymlinkEscapeBlocked(t *testing.T) {
	sftpSrv, _, srvRoot, _ := setupSFTPTestEnv(t)

	// Create an outside secret file and outside directory.
	outsideDir := t.TempDir()
	outsideFile := filepath.Join(outsideDir, "secret.txt")
	if err := os.WriteFile(outsideFile, []byte("TOP-SECRET"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Create symlinks inside serverRoot pointing outside.
	if err := os.Symlink(outsideFile, filepath.Join(srvRoot, "escape-file")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outsideDir, filepath.Join(srvRoot, "escape-dir")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outsideDir, "new-pwned.txt"), filepath.Join(srvRoot, "dangling-escape")); err != nil {
		t.Fatal(err)
	}

	sshClient, err := ssh.Dial("tcp", sftpSrv.Addr(), &ssh.ClientConfig{
		User:            "admin.srv-1",
		Auth:            []ssh.AuthMethod{ssh.Password("secretpass")},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         3 * time.Second,
	})
	if err != nil {
		t.Fatalf("dial failed: %v", err)
	}
	defer func() { _ = sshClient.Close() }()

	client, err := pkgsftp.NewClient(sshClient)
	if err != nil {
		t.Fatalf("sftp client failed: %v", err)
	}
	defer func() { _ = client.Close() }()

	// 1. Direct path traversal blocked.
	if _, err := client.Open("../../etc/passwd"); err == nil {
		t.Fatal("expected ../../etc/passwd to be blocked")
	}
	if _, err := client.Open("/../../etc/passwd"); err == nil {
		t.Fatal("expected /../../etc/passwd to be blocked")
	}

	// 2. Symlink to outside file blocked on read & write.
	if _, err := client.Open("/escape-file"); err == nil {
		t.Fatal("expected symlink to outside file to be blocked on read")
	}
	if _, err := client.Create("/escape-file"); err == nil {
		t.Fatal("expected symlink to outside file to be blocked on write")
	}

	// 3. Symlink to outside directory blocked on listing & creating new file inside it.
	if _, err := client.ReadDir("/escape-dir"); err == nil {
		t.Fatal("expected symlink to outside dir to be blocked on readdir")
	}
	if _, err := client.Create("/escape-dir/pwned.txt"); err == nil {
		t.Fatal("expected write through outside dir symlink to be blocked")
	}
	if _, err := os.Stat(filepath.Join(outsideDir, "pwned.txt")); !os.IsNotExist(err) {
		t.Fatal("file should NOT have been created outside server root")
	}

	// 4. Dangling symlink pointing outside blocked on write.
	if _, err := client.Create("/dangling-escape"); err == nil {
		t.Fatal("expected dangling symlink write to be blocked")
	}
	if _, err := os.Stat(filepath.Join(outsideDir, "new-pwned.txt")); !os.IsNotExist(err) {
		t.Fatal("dangling symlink target should NOT have been created outside server root")
	}
}

func TestSFTPRejectsNonSFTPChannels(t *testing.T) {
	sftpSrv, _, _, _ := setupSFTPTestEnv(t)

	sshClient, err := ssh.Dial("tcp", sftpSrv.Addr(), &ssh.ClientConfig{
		User:            "admin.srv-1",
		Auth:            []ssh.AuthMethod{ssh.Password("secretpass")},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         3 * time.Second,
	})
	if err != nil {
		t.Fatalf("dial failed: %v", err)
	}
	defer func() { _ = sshClient.Close() }()

	// 1. Exec must be rejected.
	sess1, err := sshClient.NewSession()
	if err != nil {
		t.Fatalf("new session failed: %v", err)
	}
	if err := sess1.Run("id"); err == nil {
		t.Fatal("expected exec request to be rejected")
	}
	_ = sess1.Close()

	// 2. Shell must be rejected.
	sess2, err := sshClient.NewSession()
	if err != nil {
		t.Fatalf("new session failed: %v", err)
	}
	if err := sess2.Shell(); err == nil {
		t.Fatal("expected shell request to be rejected")
	}
	_ = sess2.Close()

	// 3. Global tcpip-forward must be rejected.
	if _, err := sshClient.Listen("tcp", "127.0.0.1:0"); err == nil {
		t.Fatal("expected tcpip-forward request to be rejected")
	}

	// 4. Direct-tcpip channel must be rejected.
	if _, err := sshClient.Dial("tcp", "127.0.0.1:80"); err == nil {
		t.Fatal("expected direct-tcpip channel to be rejected")
	}
}

func TestSFTPSettingsEnvOverrides(t *testing.T) {
	sftpSrv, _, _, _ := setupSFTPTestEnv(t)
	t.Setenv(EnvEnabled, "true")
	t.Setenv(EnvBindAddress, "127.0.0.1")
	t.Setenv(EnvPort, "2222")

	cfg := sftpSrv.LoadConfig()
	if !cfg.Enabled || cfg.BindAddress != "127.0.0.1" || cfg.Port != 2222 {
		t.Fatalf("unexpected env-overridden config: %+v", cfg)
	}
}

func TestSFTPPasswordAuthRateLimiting(t *testing.T) {
	sftpSrv, _, _, _ := setupSFTPTestEnv(t)

	for i := range sftpPasswordRateLimitMax {
		_, err := ssh.Dial("tcp", sftpSrv.Addr(), &ssh.ClientConfig{
			User:            "admin.srv-1",
			Auth:            []ssh.AuthMethod{ssh.Password("wrongpass")},
			HostKeyCallback: ssh.InsecureIgnoreHostKey(),
			Timeout:         2 * time.Second,
		})
		if err == nil {
			t.Fatalf("attempt %d unexpectedly succeeded", i+1)
		}
	}

	// Next attempt even with valid password must be blocked by per-IP rate limit.
	client, err := ssh.Dial("tcp", sftpSrv.Addr(), &ssh.ClientConfig{
		User:            "admin.srv-1",
		Auth:            []ssh.AuthMethod{ssh.Password("secretpass")},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         2 * time.Second,
	})
	if err == nil {
		_ = client.Close()
		t.Fatal("expected rate-limited password attempt to be rejected")
	}
}
