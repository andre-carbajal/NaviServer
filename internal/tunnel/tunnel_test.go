package tunnel

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"naviserver/internal/domain"
	"naviserver/internal/storage"
)

type mockProcess struct {
	stdoutR *io.PipeReader
	stdoutW *io.PipeWriter
	stderrR *io.PipeReader
	stderrW *io.PipeWriter

	waitCh chan error
	once   sync.Once
}

func newMockProcess() *mockProcess {
	sr, sw := io.Pipe()
	er, ew := io.Pipe()
	return &mockProcess{
		stdoutR: sr,
		stdoutW: sw,
		stderrR: er,
		stderrW: ew,
		waitCh:  make(chan error, 1),
	}
}

func (p *mockProcess) Stdout() io.ReadCloser { return p.stdoutR }
func (p *mockProcess) Stderr() io.ReadCloser { return p.stderrR }
func (p *mockProcess) Wait() error           { return <-p.waitCh }
func (p *mockProcess) Kill() error {
	p.finish(errors.New("killed"))
	return nil
}

func (p *mockProcess) finish(err error) {
	p.once.Do(func() {
		_ = p.stdoutW.Close()
		_ = p.stderrW.Close()
		p.waitCh <- err
	})
}

type mockRunner struct {
	mu          sync.Mutex
	lastBin     string
	lastArgs    []string
	lastEnv     []string
	nextProc    *mockProcess
	startErr    error
	startedList []*mockProcess
}

func (r *mockRunner) Start(ctx context.Context, bin string, args []string, env []string) (Process, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.lastBin = bin
	r.lastArgs = append([]string(nil), args...)
	r.lastEnv = append([]string(nil), env...)
	if r.startErr != nil {
		return nil, r.startErr
	}
	proc := r.nextProc
	if proc == nil {
		proc = newMockProcess()
	}
	r.nextProc = nil
	r.startedList = append(r.startedList, proc)
	return proc, nil
}

func TestProviderBuildCommandAndParsing(t *testing.T) {
	srvID := "srv-1"

	// 1. Cloudflared quick tunnel
	cf := CloudflaredProvider{}
	bin, args, env, err := cf.BuildCommand(domain.Tunnel{
		Provider:  domain.TunnelProviderCloudflared,
		LocalPort: 23008,
	}, "")
	if err != nil {
		t.Fatalf("cloudflared quick tunnel error: %v", err)
	}
	if bin != "cloudflared" || len(env) != 0 || !strings.Contains(strings.Join(args, " "), "http://127.0.0.1:23008") {
		t.Fatalf("unexpected cloudflared quick cmd: bin=%s args=%v env=%v", bin, args, env)
	}

	// Cloudflared named tunnel with token
	_, args, env, err = cf.BuildCommand(domain.Tunnel{
		Provider: domain.TunnelProviderCloudflared,
		Hostname: "panel.example.com",
	}, "cf-secret-token")
	if err != nil {
		t.Fatalf("cloudflared token tunnel error: %v", err)
	}
	if strings.Contains(strings.Join(args, " "), "cf-secret-token") {
		t.Fatal("secret token should be passed via env, not command args")
	}
	if len(env) != 1 || env[0] != "TUNNEL_TOKEN=cf-secret-token" {
		t.Fatalf("expected TUNNEL_TOKEN env, got %v", env)
	}

	if got := cf.ParsePublicAddress("INF |  https://cool-server-123.trycloudflare.com  |", domain.Tunnel{}); got != "https://cool-server-123.trycloudflare.com" {
		t.Fatalf("expected trycloudflare URL, got %q", got)
	}
	if got := cf.ParsePublicAddress("INF Registered tunnel connection connIndex=0", domain.Tunnel{Hostname: "panel.example.com"}); got != "panel.example.com" {
		t.Fatalf("expected configured hostname, got %q", got)
	}

	// 2. Playit
	pl := PlayitProvider{}
	bin, args, env, err = pl.BuildCommand(domain.Tunnel{
		Provider: domain.TunnelProviderPlayit,
		Args:     []string{"--stdout"},
	}, "playit-key")
	if err != nil {
		t.Fatalf("playit build error: %v", err)
	}
	if bin != "playit" || !strings.Contains(strings.Join(args, " "), "--secret playit-key") || len(env) == 0 {
		t.Fatalf("unexpected playit cmd: bin=%s args=%v env=%v", bin, args, env)
	}
	if got := pl.ParsePublicAddress("Minecraft tunnel ready: awesome.gl.joinmc.link:25565", domain.Tunnel{}); got != "awesome.gl.joinmc.link:25565" {
		t.Fatalf("expected playit address, got %q", got)
	}

	// 3. FRP
	frp := FRPProvider{}
	bin, args, env, err = frp.BuildCommand(domain.Tunnel{
		Name:      "mc-server",
		Provider:  domain.TunnelProviderFRP,
		ServerID:  &srvID,
		LocalPort: 25565,
		Hostname:  "frp.example.com",
	}, "frp-secret")
	if err != nil {
		t.Fatalf("frp build error: %v", err)
	}
	if bin != "frpc" || args[0] != "tcp" || !strings.Contains(strings.Join(args, " "), "-l 25565") || len(env) != 1 || env[0] != "FRP_TOKEN=frp-secret" {
		t.Fatalf("unexpected frp cmd: bin=%s args=%v env=%v", bin, args, env)
	}
	if got := frp.ParsePublicAddress("[mc-server] start proxy success", domain.Tunnel{Hostname: "frp.example.com"}); got != "frp.example.com" {
		t.Fatalf("expected frp hostname, got %q", got)
	}
}

func TestTunnelSecretEncryptionAndPreservation(t *testing.T) {
	store, err := storage.NewGormStore(filepath.Join(t.TempDir(), "tunnels.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()
	store.SetSecretKey("super-secret-jwt-key")

	tun := &domain.Tunnel{
		Name:      "Panel Tunnel",
		Provider:  domain.TunnelProviderCloudflared,
		LocalPort: 23008,
		Enabled:   true,
		Secret:    "my-sensitive-token",
	}
	if err := store.CreateTunnel(tun); err != nil {
		t.Fatal(err)
	}
	if !tun.HasSecret {
		t.Fatal("expected HasSecret to be true")
	}

	// Update without changing secret -> secret must be preserved.
	tun.Name = "Panel Tunnel Renamed"
	tun.Secret = ""
	if err := store.UpdateTunnel(tun, false); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.GetTunnel(tun.ID)
	if err != nil || loaded == nil {
		t.Fatalf("failed to load tunnel: %v", err)
	}
	if loaded.Secret != "my-sensitive-token" || !loaded.HasSecret {
		t.Fatalf("expected secret to be preserved, got secret=%q hasSecret=%v", loaded.Secret, loaded.HasSecret)
	}

	// TunnelView must redact raw secret.
	mgr := NewManager(store, 23008)
	view, err := mgr.GetView(tun.ID)
	if err != nil || view == nil {
		t.Fatalf("failed to get view: %v", err)
	}
	if view.Secret != "" || !view.HasSecret {
		t.Fatalf("expected view secret redacted and has_secret=true, got secret=%q has_secret=%v", view.Secret, view.HasSecret)
	}
}

func TestTunnelManagerLifecycleAndRingBuffer(t *testing.T) {
	store, err := storage.NewGormStore(filepath.Join(t.TempDir(), "mgr.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()

	srvID := "srv-1"
	tun := &domain.Tunnel{
		Name:      "Game Tunnel",
		Provider:  domain.TunnelProviderCloudflared,
		ServerID:  &srvID,
		LocalPort: 25565,
		Enabled:   true,
		AutoStart: true,
	}
	if err := store.CreateTunnel(tun); err != nil {
		t.Fatal(err)
	}

	mgr := NewManager(store, 23008)
	runner := &mockRunner{}
	proc := newMockProcess()
	runner.nextProc = proc
	mgr.SetCommandRunner(runner)

	view, err := mgr.Start(tun.ID)
	if err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	if view.Status != domain.TunnelStatusRunning {
		t.Fatalf("expected status running, got %s", view.Status)
	}

	// Emit >200 lines including a trycloudflare URL.
	for i := 1; i <= 250; i++ {
		_, _ = fmt.Fprintf(proc.stdoutW, "line-%d\n", i)
	}
	_, _ = fmt.Fprintln(proc.stderrW, "INF | https://alpha-mc.trycloudflare.com |")

	// Wait briefly for log reader goroutines to process.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if addr := mgr.GetRunningPublicAddressForServer(srvID); addr == "https://alpha-mc.trycloudflare.com" {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}

	if got := mgr.GetRunningPublicAddressForServer(srvID); got != "https://alpha-mc.trycloudflare.com" {
		t.Fatalf("expected parsed public address, got %q", got)
	}

	logs := mgr.Logs(tun.ID)
	if len(logs) != DefaultLogBufferSize {
		t.Fatalf("expected bounded log buffer of %d lines, got %d", DefaultLogBufferSize, len(logs))
	}
	if logs[0] == "line-1" {
		t.Fatal("expected oldest lines to be evicted from ring buffer")
	}

	// Stop cleanly.
	stoppedView, err := mgr.Stop(tun.ID)
	if err != nil {
		t.Fatalf("Stop failed: %v", err)
	}
	if stoppedView.Status != domain.TunnelStatusStopped {
		t.Fatalf("expected status stopped, got %s", stoppedView.Status)
	}
	if got := mgr.GetRunningPublicAddressForServer(srvID); got != "" {
		t.Fatalf("expected empty public address after stop, got %q", got)
	}

	// Test AutoStart & Shutdown.
	autoProc := newMockProcess()
	runner.nextProc = autoProc
	mgr.StartAutoStart(context.Background())

	v2, _ := mgr.GetView(tun.ID)
	if v2.Status != domain.TunnelStatusRunning {
		t.Fatalf("expected auto_start tunnel to be running, got %s", v2.Status)
	}

	if err := mgr.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown failed: %v", err)
	}
	v3, _ := mgr.GetView(tun.ID)
	if v3.Status != domain.TunnelStatusStopped {
		t.Fatalf("expected tunnel stopped after shutdown, got %s", v3.Status)
	}
}
