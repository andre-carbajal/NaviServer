package tunnel

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"naviserver/internal/domain"
	"naviserver/internal/storage"
)

const DefaultLogBufferSize = 200

// Process represents a running tunnel subprocess.
type Process interface {
	Stdout() io.ReadCloser
	Stderr() io.ReadCloser
	Wait() error
	Kill() error
}

// CommandRunner spawns tunnel subprocesses. Replaceable in tests.
type CommandRunner interface {
	Start(ctx context.Context, bin string, args []string, env []string) (Process, error)
}

type execProcess struct {
	cmd    *exec.Cmd
	stdout io.ReadCloser
	stderr io.ReadCloser
}

func (p *execProcess) Stdout() io.ReadCloser { return p.stdout }
func (p *execProcess) Stderr() io.ReadCloser { return p.stderr }
func (p *execProcess) Wait() error           { return p.cmd.Wait() }
func (p *execProcess) Kill() error {
	if p.cmd != nil && p.cmd.Process != nil {
		return p.cmd.Process.Kill()
	}
	return nil
}

type execCommandRunner struct{}

func (execCommandRunner) Start(ctx context.Context, bin string, args []string, env []string) (Process, error) {
	cmd := exec.CommandContext(ctx, bin, args...)
	if len(env) > 0 {
		cmd.Env = append(os.Environ(), env...)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &execProcess{
		cmd:    cmd,
		stdout: stdout,
		stderr: stderr,
	}, nil
}

// logRingBuffer stores at most cap lines in FIFO order.
type logRingBuffer struct {
	mu    sync.RWMutex
	lines []string
	cap   int
}

func newLogRingBuffer(capacity int) *logRingBuffer {
	if capacity <= 0 {
		capacity = DefaultLogBufferSize
	}
	return &logRingBuffer{
		lines: make([]string, 0, capacity),
		cap:   capacity,
	}
}

func (b *logRingBuffer) Append(line string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.lines) >= b.cap {
		copy(b.lines, b.lines[1:])
		b.lines[len(b.lines)-1] = line
		return
	}
	b.lines = append(b.lines, line)
}

func (b *logRingBuffer) Lines() []string {
	b.mu.RLock()
	defer b.mu.RUnlock()
	out := make([]string, len(b.lines))
	copy(out, b.lines)
	return out
}

func (b *logRingBuffer) Reset() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.lines = b.lines[:0]
}

type tunnelRuntime struct {
	status        string
	publicAddress string
	lastError     string
	startedAt     *time.Time
	logs          *logRingBuffer
	cancel        context.CancelFunc
	proc          Process
	stopping      bool
	done          chan struct{}
}

// Manager supervises pluggable tunnel processes and exposes live TunnelViews.
type Manager struct {
	store     *storage.GormStore
	panelPort int

	mu        sync.RWMutex
	providers map[string]Provider
	runtimes  map[string]*tunnelRuntime
	runner    CommandRunner
}

func NewManager(store *storage.GormStore, panelPort int) *Manager {
	m := &Manager{
		store:     store,
		panelPort: panelPort,
		providers: make(map[string]Provider),
		runtimes:  make(map[string]*tunnelRuntime),
		runner:    execCommandRunner{},
	}
	m.RegisterProvider(CloudflaredProvider{})
	m.RegisterProvider(PlayitProvider{})
	m.RegisterProvider(FRPProvider{})
	return m
}

func (m *Manager) SetCommandRunner(r CommandRunner) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if r == nil {
		m.runner = execCommandRunner{}
		return
	}
	m.runner = r
}

func (m *Manager) RegisterProvider(p Provider) {
	if p == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.providers[p.Name()] = p
}

func (m *Manager) GetProvider(name string) (Provider, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	p, ok := m.providers[name]
	return p, ok
}

func (m *Manager) ensureRuntimeLocked(id string) *tunnelRuntime {
	rt, ok := m.runtimes[id]
	if !ok {
		rt = &tunnelRuntime{
			status: domain.TunnelStatusStopped,
			logs:   newLogRingBuffer(DefaultLogBufferSize),
		}
		m.runtimes[id] = rt
	}
	return rt
}

func (m *Manager) buildView(t domain.Tunnel) domain.TunnelView {
	m.mu.RLock()
	rt := m.runtimes[t.ID]
	status := domain.TunnelStatusStopped
	publicAddr := ""
	lastErr := ""
	var startedAt *time.Time
	if rt != nil {
		status = rt.status
		publicAddr = rt.publicAddress
		lastErr = rt.lastError
		if rt.startedAt != nil {
			ts := *rt.startedAt
			startedAt = &ts
		}
	}
	m.mu.RUnlock()

	t.Secret = ""
	return domain.TunnelView{
		Tunnel:        t,
		Status:        status,
		PublicAddress: publicAddr,
		LastError:     lastErr,
		StartedAt:     startedAt,
	}
}

func (m *Manager) ListViews() ([]domain.TunnelView, error) {
	tunnels, err := m.store.ListTunnels()
	if err != nil {
		return nil, err
	}
	views := make([]domain.TunnelView, 0, len(tunnels))
	for _, t := range tunnels {
		views = append(views, m.buildView(t))
	}
	return views, nil
}

func (m *Manager) ListServerViews(serverID string) ([]domain.TunnelView, error) {
	tunnels, err := m.store.ListTunnelsByServerID(serverID)
	if err != nil {
		return nil, err
	}
	views := make([]domain.TunnelView, 0, len(tunnels))
	for _, t := range tunnels {
		views = append(views, m.buildView(t))
	}
	return views, nil
}

func (m *Manager) GetView(id string) (*domain.TunnelView, error) {
	t, err := m.store.GetTunnel(id)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, nil
	}
	v := m.buildView(*t)
	return &v, nil
}

func (m *Manager) Logs(id string) []string {
	m.mu.RLock()
	rt := m.runtimes[id]
	m.mu.RUnlock()
	if rt == nil || rt.logs == nil {
		return []string{}
	}
	return rt.logs.Lines()
}

func (m *Manager) GetRunningPublicAddressForServer(serverID string) string {
	if m == nil || m.store == nil || serverID == "" {
		return ""
	}
	tunnels, err := m.store.ListTunnelsByServerID(serverID)
	if err != nil {
		return ""
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, t := range tunnels {
		rt := m.runtimes[t.ID]
		if rt != nil && rt.status == domain.TunnelStatusRunning && strings.TrimSpace(rt.publicAddress) != "" {
			return strings.TrimSpace(rt.publicAddress)
		}
	}
	return ""
}

func (m *Manager) Start(id string) (*domain.TunnelView, error) {
	t, err := m.store.GetTunnel(id)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, errors.New("tunnel not found")
	}

	provider, ok := m.GetProvider(t.Provider)
	if !ok {
		return nil, fmt.Errorf("unsupported tunnel provider: %s", t.Provider)
	}

	// Resolve default local port if not explicitly configured.
	effective := *t
	if effective.LocalPort <= 0 {
		if effective.ServerID == nil || *effective.ServerID == "" {
			effective.LocalPort = m.panelPort
		} else {
			if srv, err := m.store.GetServerByID(*effective.ServerID); err == nil && srv != nil && srv.Port > 0 {
				effective.LocalPort = srv.Port
			}
		}
	}

	bin, args, env, err := provider.BuildCommand(effective, effective.Secret)
	if err != nil {
		m.mu.Lock()
		rt := m.ensureRuntimeLocked(id)
		rt.status = domain.TunnelStatusError
		rt.lastError = err.Error()
		m.mu.Unlock()
		v := m.buildView(*t)
		return &v, err
	}

	m.mu.Lock()
	rt := m.ensureRuntimeLocked(id)
	if rt.status == domain.TunnelStatusRunning || rt.status == domain.TunnelStatusStarting {
		m.mu.Unlock()
		v := m.buildView(*t)
		return &v, nil
	}

	procCtx, cancel := context.WithCancel(context.Background())
	now := time.Now().UTC()
	rt.status = domain.TunnelStatusStarting
	rt.lastError = ""
	rt.publicAddress = strings.TrimSpace(effective.Hostname)
	rt.startedAt = &now
	rt.stopping = false
	rt.cancel = cancel
	rt.logs.Reset()
	runner := m.runner
	m.mu.Unlock()

	proc, err := runner.Start(procCtx, bin, args, env)
	if err != nil {
		cancel()
		m.mu.Lock()
		rt.status = domain.TunnelStatusError
		rt.lastError = err.Error()
		rt.cancel = nil
		rt.proc = nil
		m.mu.Unlock()
		v := m.buildView(*t)
		return &v, err
	}

	done := make(chan struct{})
	m.mu.Lock()
	rt.proc = proc
	rt.status = domain.TunnelStatusRunning
	rt.done = done
	m.mu.Unlock()

	var ioWG sync.WaitGroup
	readStream := func(r io.ReadCloser) {
		defer ioWG.Done()
		if r == nil {
			return
		}
		defer func() { _ = r.Close() }()
		scanner := bufio.NewScanner(r)
		scanner.Buffer(make([]byte, 0, 64*1024), 512*1024)
		for scanner.Scan() {
			line := scanner.Text()
			rt.logs.Append(line)
			if addr := provider.ParsePublicAddress(line, effective); addr != "" {
				m.mu.Lock()
				rt.publicAddress = addr
				m.mu.Unlock()
			}
		}
	}

	ioWG.Add(2)
	go readStream(proc.Stdout())
	go readStream(proc.Stderr())

	go func() {
		defer close(done)
		waitErr := proc.Wait()
		ioWG.Wait()

		m.mu.Lock()
		defer m.mu.Unlock()
		// Ensure this watcher still corresponds to the active runtime instance.
		if rt.proc != proc {
			return
		}
		rt.proc = nil
		if rt.cancel != nil {
			rt.cancel()
			rt.cancel = nil
		}
		if rt.stopping {
			rt.status = domain.TunnelStatusStopped
			rt.lastError = ""
			rt.publicAddress = ""
			rt.startedAt = nil
			rt.stopping = false
			return
		}
		if waitErr != nil {
			rt.status = domain.TunnelStatusError
			rt.lastError = waitErr.Error()
		} else {
			rt.status = domain.TunnelStatusStopped
			rt.lastError = ""
		}
	}()

	v := m.buildView(*t)
	return &v, nil
}

func (m *Manager) Stop(id string) (*domain.TunnelView, error) {
	t, err := m.store.GetTunnel(id)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, errors.New("tunnel not found")
	}

	m.stopRuntime(id)
	v := m.buildView(*t)
	return &v, nil
}

func (m *Manager) stopRuntime(id string) {
	m.mu.Lock()
	rt := m.runtimes[id]
	if rt == nil {
		m.mu.Unlock()
		return
	}
	rt.stopping = true
	cancel := rt.cancel
	proc := rt.proc
	done := rt.done
	if proc == nil {
		rt.status = domain.TunnelStatusStopped
		rt.lastError = ""
		rt.publicAddress = ""
		rt.startedAt = nil
		rt.stopping = false
	}
	m.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if proc != nil {
		_ = proc.Kill()
	}
	if done != nil {
		select {
		case <-done:
		case <-time.After(3 * time.Second):
		}
	}
}

func (m *Manager) DeleteRuntime(id string) {
	m.stopRuntime(id)
	m.mu.Lock()
	delete(m.runtimes, id)
	m.mu.Unlock()
}

// StartAutoStart launches all enabled tunnels with auto_start=true.
func (m *Manager) StartAutoStart(ctx context.Context) {
	if m == nil || m.store == nil {
		return
	}
	tunnels, err := m.store.ListAutoStartTunnels()
	if err != nil {
		return
	}
	for _, t := range tunnels {
		if ctx != nil && ctx.Err() != nil {
			return
		}
		_, _ = m.Start(t.ID)
	}
}

// Shutdown cleanly stops all running tunnel processes.
func (m *Manager) Shutdown(ctx context.Context) error {
	if m == nil {
		return nil
	}
	m.mu.RLock()
	ids := make([]string, 0, len(m.runtimes))
	for id := range m.runtimes {
		ids = append(ids, id)
	}
	m.mu.RUnlock()

	var wg sync.WaitGroup
	for _, id := range ids {
		wg.Add(1)
		go func(tid string) {
			defer wg.Done()
			m.stopRuntime(tid)
		}(id)
	}

	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	if ctx == nil {
		<-done
		return nil
	}
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
