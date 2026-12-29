package tunnel

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"naviserver/internal/domain"
	"naviserver/internal/logging"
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
	store       *storage.GormStore
	panelPort   int
	dataDir     string
	serversPath string

	mu            sync.RWMutex
	pluginHook    PluginTunnelHook
	providers     map[string]Provider
	runtimes      map[string]*tunnelRuntime
	agentRuntimes map[string]*tunnelRuntime
	activeServers map[string]bool
	runner        CommandRunner
	playit        *PlayitClient
}

func NewManager(store *storage.GormStore, panelPort int) *Manager {
	m := &Manager{
		store:         store,
		panelPort:     panelPort,
		providers:     make(map[string]Provider),
		runtimes:      make(map[string]*tunnelRuntime),
		agentRuntimes: make(map[string]*tunnelRuntime),
		activeServers: make(map[string]bool),
		runner:        execCommandRunner{},
		playit:        NewPlayitClient(),
	}
	m.RegisterProvider(PlayitProvider{})
	return m
}

// SetDataDir sets the directory used for managed tunnel binaries and runtime state.
func (m *Manager) SetDataDir(dir string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.dataDir = strings.TrimSpace(dir)
}

// DataDir returns the configured data directory.
func (m *Manager) DataDir() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.dataDir
}

// SetServersPath sets the root directory where server folders live.
func (m *Manager) SetServersPath(dir string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.serversPath = strings.TrimSpace(dir)
}

// ServersPath returns the configured servers root directory, falling back to
// filepath.Join(dataDir, "servers") when unset.
func (m *Manager) ServersPath() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.serversPath != "" {
		return m.serversPath
	}
	if m.dataDir != "" {
		return filepath.Join(m.dataDir, "servers")
	}
	return ""
}

// Playit returns the configured Playit.gg API & binary client.
func (m *Manager) Playit() *PlayitClient {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.playit == nil {
		return NewPlayitClient()
	}
	return m.playit
}

// SetPlayitClient overrides the Playit.gg client (primarily for testing).
func (m *Manager) SetPlayitClient(client *PlayitClient) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if client == nil {
		m.playit = NewPlayitClient()
		return
	}
	m.playit = client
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

func (m *Manager) ensureAgentRuntimeLocked(agentID string) *tunnelRuntime {
	rt, ok := m.agentRuntimes[agentID]
	if !ok {
		rt = &tunnelRuntime{
			status: domain.TunnelStatusStopped,
			logs:   newLogRingBuffer(DefaultLogBufferSize),
		}
		m.agentRuntimes[agentID] = rt
	}
	return rt
}

func (m *Manager) buildView(t domain.Tunnel) domain.TunnelView {
	m.mu.RLock()
	status := domain.TunnelStatusStopped
	publicAddr := ""
	lastErr := ""
	var startedAt *time.Time

	if t.AgentID != nil && strings.TrimSpace(*t.AgentID) != "" {
		rt := m.agentRuntimes[strings.TrimSpace(*t.AgentID)]
		publicAddr = strings.TrimSpace(t.Hostname)
		if rt != nil {
			status = rt.status
			lastErr = rt.lastError
			if publicAddr == "" {
				publicAddr = rt.publicAddress
			}
			if rt.startedAt != nil {
				ts := *rt.startedAt
				startedAt = &ts
			}
		}
	} else {
		rt := m.runtimes[t.ID]
		if rt != nil {
			status = rt.status
			publicAddr = rt.publicAddress
			lastErr = rt.lastError
			if rt.startedAt != nil {
				ts := *rt.startedAt
				startedAt = &ts
			}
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

func (m *Manager) buildAgentView(a domain.PlayitAgent, tunnels []domain.Tunnel) domain.PlayitAgentView {
	m.mu.RLock()
	rt := m.agentRuntimes[a.ID]
	status := domain.TunnelStatusStopped
	lastErr := ""
	var startedAt *time.Time
	if rt != nil {
		status = rt.status
		lastErr = rt.lastError
		if rt.startedAt != nil {
			ts := *rt.startedAt
			startedAt = &ts
		}
	}
	m.mu.RUnlock()

	tunnelViews := make([]domain.TunnelView, 0, len(tunnels))
	for _, t := range tunnels {
		tunnelViews = append(tunnelViews, m.buildView(t))
	}

	a.Secret = ""
	return domain.PlayitAgentView{
		PlayitAgent: a,
		Status:      status,
		LastError:   lastErr,
		StartedAt:   startedAt,
		Tunnels:     tunnelViews,
	}
}

func (m *Manager) ListAgents() ([]domain.PlayitAgentView, error) {
	agents, err := m.store.ListPlayitAgents()
	if err != nil {
		return nil, err
	}
	views := make([]domain.PlayitAgentView, 0, len(agents))
	for _, a := range agents {
		tunnels, err := m.store.ListTunnelsByAgentID(a.ID)
		if err != nil {
			return nil, err
		}
		views = append(views, m.buildAgentView(a, tunnels))
	}
	return views, nil
}

func (m *Manager) GetAgent(id string) (*domain.PlayitAgentView, error) {
	a, err := m.store.GetPlayitAgent(id)
	if err != nil {
		return nil, err
	}
	if a == nil {
		return nil, nil
	}
	tunnels, err := m.store.ListTunnelsByAgentID(a.ID)
	if err != nil {
		return nil, err
	}
	v := m.buildAgentView(*a, tunnels)
	return &v, nil
}

func (m *Manager) CreateAgent(agent *domain.PlayitAgent) (*domain.PlayitAgentView, error) {
	if agent == nil {
		return nil, errors.New("playit agent is required")
	}
	if err := m.store.CreatePlayitAgent(agent); err != nil {
		return nil, err
	}
	return m.GetAgent(agent.ID)
}

func (m *Manager) DeleteAgent(id string) error {
	agent, err := m.store.GetPlayitAgent(id)
	if err != nil {
		return err
	}
	if agent == nil {
		return errors.New("playit agent not found")
	}

	m.stopAgentRuntime(id)
	m.mu.Lock()
	delete(m.agentRuntimes, id)
	m.mu.Unlock()

	tunnels, err := m.store.ListTunnelsByAgentID(id)
	if err == nil && len(tunnels) > 0 {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		client := m.Playit()
		for _, t := range tunnels {
			if strings.TrimSpace(t.PlayitTunnelID) != "" && strings.TrimSpace(agent.Secret) != "" {
				if delErr := client.DeleteTunnel(ctx, agent.Secret, t.PlayitTunnelID); delErr != nil {
					logging.Component("tunnel").Warn("best-effort Playit tunnel delete failed", "agent_id", id, "playit_tunnel_id", t.PlayitTunnelID, "error", delErr)
				}
			}
			m.DeleteRuntime(t.ID)
		}
	}

	if err := m.store.DeleteTunnelsByAgentID(id); err != nil {
		return err
	}
	return m.store.DeletePlayitAgent(id)
}

func (m *Manager) LogsForAgent(id string) []string {
	m.mu.RLock()
	rt := m.agentRuntimes[id]
	m.mu.RUnlock()
	if rt == nil || rt.logs == nil {
		return []string{}
	}
	return rt.logs.Lines()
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
	if rt != nil && rt.logs != nil {
		return rt.logs.Lines()
	}
	if m.store != nil {
		if t, err := m.store.GetTunnel(id); err == nil && t != nil && t.AgentID != nil && strings.TrimSpace(*t.AgentID) != "" {
			return m.LogsForAgent(strings.TrimSpace(*t.AgentID))
		}
	}
	return []string{}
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
		if t.AgentID != nil && strings.TrimSpace(*t.AgentID) != "" {
			rt := m.agentRuntimes[strings.TrimSpace(*t.AgentID)]
			if rt != nil && rt.status == domain.TunnelStatusRunning {
				if addr := strings.TrimSpace(t.Hostname); addr != "" {
					return addr
				}
				if addr := strings.TrimSpace(rt.publicAddress); addr != "" {
					return addr
				}
			}
			continue
		}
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
	if effective.Provider == domain.TunnelProviderPlayit && strings.TrimSpace(effective.BinaryPath) == "" {
		if st := DetectPlayitBinary("", m.DataDir()); st.Installed {
			effective.BinaryPath = st.BinaryPath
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
		logging.Component("tunnel").Error("failed to start tunnel process", "id", id, "name", effective.Name, "provider", effective.Provider, "error", err)
		v := m.buildView(*t)
		return &v, err
	}

	done := make(chan struct{})
	m.mu.Lock()
	rt.proc = proc
	rt.status = domain.TunnelStatusRunning
	rt.done = done
	m.mu.Unlock()
	logging.Component("tunnel").Info("tunnel started", "id", id, "name", effective.Name, "provider", effective.Provider, "local_port", effective.LocalPort)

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
				changed := rt.publicAddress != addr
				rt.publicAddress = addr
				m.mu.Unlock()
				if changed {
					logging.Component("tunnel").Info("tunnel public address discovered", "id", id, "name", effective.Name, "address", addr)
				}
			}
		}
	}

	ioWG.Add(2)
	go readStream(proc.Stdout())
	go readStream(proc.Stderr())

	if effective.Provider == domain.TunnelProviderPlayit && strings.TrimSpace(effective.Secret) != "" {
		go m.syncPlayitPublicAddress(procCtx, rt, proc, effective)
	}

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
			logging.Component("tunnel").Info("tunnel stopped", "id", id, "name", effective.Name)
			return
		}
		if waitErr != nil {
			rt.status = domain.TunnelStatusError
			rt.lastError = waitErr.Error()
			logging.Component("tunnel").Error("tunnel process exited with error", "id", id, "name", effective.Name, "provider", effective.Provider, "error", waitErr)
		} else {
			rt.status = domain.TunnelStatusStopped
			rt.lastError = ""
			logging.Component("tunnel").Info("tunnel exited", "id", id, "name", effective.Name)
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

// StartAgent starts the single shared playitd process for the given PlayitAgent.
func (m *Manager) StartAgent(agentID string) (*domain.PlayitAgentView, error) {
	agent, err := m.store.GetPlayitAgent(agentID)
	if err != nil {
		return nil, err
	}
	if agent == nil {
		return nil, errors.New("playit agent not found")
	}
	if strings.TrimSpace(agent.Secret) == "" {
		return nil, errors.New("playit agent has no secret key")
	}

	binPath := strings.TrimSpace(agent.BinaryPath)
	if binPath == "" {
		if st := DetectPlayitBinary("", m.DataDir()); st.Installed {
			binPath = st.BinaryPath
		}
	}

	provider := PlayitProvider{}
	synthetic := domain.Tunnel{
		ID:         "agent-" + agent.ID,
		Name:       agent.Name,
		Provider:   domain.TunnelProviderPlayit,
		BinaryPath: binPath,
	}
	bin, args, env, err := provider.BuildCommand(synthetic, agent.Secret)
	if err != nil {
		m.mu.Lock()
		rt := m.ensureAgentRuntimeLocked(agentID)
		rt.status = domain.TunnelStatusError
		rt.lastError = err.Error()
		m.mu.Unlock()
		v, _ := m.GetAgent(agentID)
		return v, err
	}

	m.mu.Lock()
	rt := m.ensureAgentRuntimeLocked(agentID)
	if rt.status == domain.TunnelStatusRunning || rt.status == domain.TunnelStatusStarting {
		m.mu.Unlock()
		return m.GetAgent(agentID)
	}

	procCtx, cancel := context.WithCancel(context.Background())
	now := time.Now().UTC()
	rt.status = domain.TunnelStatusStarting
	rt.lastError = ""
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
		logging.Component("tunnel").Error("failed to start Playit agent process", "agent_id", agentID, "name", agent.Name, "error", err)
		v, _ := m.GetAgent(agentID)
		return v, err
	}

	done := make(chan struct{})
	m.mu.Lock()
	rt.proc = proc
	rt.status = domain.TunnelStatusRunning
	rt.done = done
	m.mu.Unlock()
	logging.Component("tunnel").Info("Playit agent started", "agent_id", agentID, "name", agent.Name)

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
			rt.startedAt = nil
			rt.stopping = false
			logging.Component("tunnel").Info("Playit agent stopped", "agent_id", agentID, "name", agent.Name)
			return
		}
		if waitErr != nil {
			rt.status = domain.TunnelStatusError
			rt.lastError = waitErr.Error()
			logging.Component("tunnel").Error("Playit agent process exited with error", "agent_id", agentID, "name", agent.Name, "error", waitErr)
		} else {
			rt.status = domain.TunnelStatusStopped
			rt.lastError = ""
			logging.Component("tunnel").Info("Playit agent exited", "agent_id", agentID, "name", agent.Name)
		}
	}()

	return m.GetAgent(agentID)
}

// StopAgent stops the shared playitd process for the given PlayitAgent.
func (m *Manager) StopAgent(agentID string) (*domain.PlayitAgentView, error) {
	agent, err := m.store.GetPlayitAgent(agentID)
	if err != nil {
		return nil, err
	}
	if agent == nil {
		return nil, errors.New("playit agent not found")
	}
	m.stopAgentRuntime(agentID)
	return m.GetAgent(agentID)
}

func (m *Manager) stopAgentRuntime(agentID string) {
	m.mu.Lock()
	rt := m.agentRuntimes[agentID]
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

func (m *Manager) hasActiveServerForAgent(agentID string) bool {
	tunnels, err := m.store.ListTunnelsByAgentID(agentID)
	if err != nil {
		return false
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, t := range tunnels {
		if t.Enabled && t.ServerID != nil && m.activeServers[strings.TrimSpace(*t.ServerID)] {
			return true
		}
	}
	return false
}

// EnableForServer allocates a Playit.gg tunnel on the chosen agent and binds it to the server.
// An optional custom tunnel name may be passed; when omitted or empty, srv.Name is used.
func (m *Manager) EnableForServer(ctx context.Context, srv *domain.Server, agentID string, customName ...string) (*domain.TunnelView, error) {
	if srv == nil || strings.TrimSpace(srv.ID) == "" {
		return nil, errors.New("server is required")
	}
	if !m.IsServerTunnelSupported(ctx, srv) {
		return nil, ErrTunnelsUnsupported
	}
	aid := strings.TrimSpace(agentID)
	if aid == "" {
		return nil, errors.New("agent_id is required")
	}
	if ctx == nil {
		ctx = context.Background()
	}

	agent, err := m.store.GetPlayitAgent(aid)
	if err != nil {
		return nil, err
	}
	if agent == nil {
		return nil, errors.New("playit agent not found")
	}
	if strings.TrimSpace(agent.Secret) == "" {
		return nil, errors.New("playit agent has no secret key")
	}

	// If the server already has an agent-backed Playit tunnel on a different agent, disable it first.
	var existingSameAgent *domain.Tunnel
	if existingList, err := m.store.ListTunnelsByServerID(srv.ID); err == nil {
		for i := range existingList {
			et := &existingList[i]
			if et.AgentID != nil && strings.TrimSpace(*et.AgentID) != "" {
				if strings.TrimSpace(*et.AgentID) == aid {
					existingSameAgent = et
				} else {
					_ = m.DisableForServer(ctx, srv.ID)
					break
				}
			}
		}
	}

	proto := m.ProtocolForServer(ctx, srv)
	localPort := srv.Port
	if localPort <= 0 {
		localPort = 25565
	}

	resolvedName := ""
	if len(customName) > 0 {
		resolvedName = strings.TrimSpace(customName[0])
	}
	if resolvedName == "" {
		resolvedName = strings.TrimSpace(srv.Name)
	}
	if resolvedName == "" {
		resolvedName = "Playit.gg Tunnel"
	}

	localIP := m.LocalIPForServer(ctx, srv)
	tunnelType := m.PlayitTunnelTypeForServer(ctx, srv)
	ensured, err := m.Playit().EnsureTunnelWithSpec(ctx, agent.Secret, localIP, localPort, proto, tunnelType, resolvedName)
	if shouldBootstrapPlayitAgent(err) {
		// Older claimed agents may have a non-semver version until playitd connects once.
		// Bootstrap the agent briefly so playitd registers its real version, then retry.
		logging.Component("tunnel").Info("Playit reported recoverable agent capability error; bootstrapping playitd to register agent version", "agent_id", aid, "error", err)
		bootstrapped := false
		if _, startErr := m.StartAgent(aid); startErr == nil {
			bootstrapped = true
			for attempt := 0; attempt < 6; attempt++ {
				select {
				case <-ctx.Done():
					err = ctx.Err()
				case <-time.After(time.Second):
					ensured, err = m.Playit().EnsureTunnelWithSpec(ctx, agent.Secret, localIP, localPort, proto, tunnelType, resolvedName)
				}
				if err == nil || !shouldBootstrapPlayitAgent(err) {
					break
				}
			}
		}
		if bootstrapped && srv.Status != "RUNNING" && srv.Status != "STARTING" && !m.hasActiveServerForAgent(aid) {
			m.stopAgentRuntime(aid)
		}
	}
	if err != nil {
		return nil, err
	}
	publicAddr := ""
	allocatedAddr := ""
	playitTunnelID := ""
	if ensured != nil {
		publicAddr = strings.TrimSpace(ensured.PublicAddress())
		allocatedAddr = strings.TrimSpace(ensured.AllocatedAddress())
		playitTunnelID = strings.TrimSpace(ensured.ID)
	}

	srvID := srv.ID
	var tunID string
	if existingSameAgent != nil {
		existingSameAgent.Name = resolvedName
		existingSameAgent.PlayitTunnelID = playitTunnelID
		existingSameAgent.Protocol = proto
		existingSameAgent.LocalPort = localPort
		if publicAddr != "" {
			existingSameAgent.Hostname = publicAddr
		}
		existingSameAgent.Enabled = true
		if err := m.store.UpdateTunnel(existingSameAgent, false); err != nil {
			return nil, err
		}
		tunID = existingSameAgent.ID
	} else {
		tun := &domain.Tunnel{
			Name:           resolvedName,
			Provider:       domain.TunnelProviderPlayit,
			ServerID:       &srvID,
			AgentID:        &aid,
			PlayitTunnelID: playitTunnelID,
			Protocol:       proto,
			LocalPort:      localPort,
			Hostname:       publicAddr,
			Args:           []string{},
			Enabled:        true,
			AutoStart:      false,
		}
		if err := m.store.CreateTunnel(tun); err != nil {
			return nil, err
		}
		tunID = tun.ID
	}

	syncAddr := allocatedAddr
	if syncAddr == "" {
		syncAddr = publicAddr
	}
	if syncAddr == "" {
		syncAddr = "playit"
	}
	m.SyncServerTunnel(ctx, srv, domain.TunnelProviderPlayit, true, syncAddr, localPort)

	if srv.Status == "RUNNING" || srv.Status == "STARTING" {
		m.mu.Lock()
		m.activeServers[srv.ID] = true
		m.mu.Unlock()
		if _, err := m.StartAgent(aid); err != nil {
			logging.Component("tunnel").Warn("failed to start Playit agent after enabling server tunnel", "server_id", srv.ID, "agent_id", aid, "error", err)
		}
	}

	return m.GetView(tunID)
}

// SyncServerPort updates any active Playit tunnel bound to srv with its current
// local port and local IP via POST /v1/tunnels/config.
func (m *Manager) SyncServerPort(ctx context.Context, srv *domain.Server) error {
	if m == nil || m.store == nil || srv == nil || strings.TrimSpace(srv.ID) == "" {
		return nil
	}
	if srv.Port <= 0 {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}

	tunnels, err := m.store.ListTunnelsByServerID(srv.ID)
	if err != nil {
		return err
	}

	localIP := m.LocalIPForServer(ctx, srv)
	isBidirectional := m.ProtocolForServer(ctx, srv) == "both"
	client := m.Playit()

	var firstErr error
	for i := range tunnels {
		t := tunnels[i]
		if !t.Enabled || t.Provider != domain.TunnelProviderPlayit {
			continue
		}
		if t.LocalPort != srv.Port {
			t.LocalPort = srv.Port
			if err := m.store.UpdateTunnel(&t, false); err != nil && firstErr == nil {
				firstErr = err
			}
		}

		playitID := strings.TrimSpace(t.PlayitTunnelID)
		if playitID == "" {
			continue
		}
		secret := strings.TrimSpace(t.Secret)
		if t.AgentID != nil && strings.TrimSpace(*t.AgentID) != "" {
			agent, aErr := m.store.GetPlayitAgent(strings.TrimSpace(*t.AgentID))
			if aErr != nil {
				if firstErr == nil {
					firstErr = aErr
				}
				continue
			}
			if agent == nil || strings.TrimSpace(agent.Secret) == "" {
				continue
			}
			secret = strings.TrimSpace(agent.Secret)
		}
		if secret == "" {
			continue
		}
		if err := client.UpdateTunnelConfig(ctx, secret, playitID, localIP, srv.Port, isBidirectional); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func shouldBootstrapPlayitAgent(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "AgentVersionTooOld") ||
		strings.Contains(msg, "InvalidTunnelConfig") ||
		strings.Contains(msg, "TunnelTypeNotSupported") ||
		strings.Contains(msg, "UnknownField")
}

// DisableForServer removes all tunnels bound to the server, releases Playit tunnel slots,
// and stops any shared agent only if no other active server uses it. Never deletes the agent.
func (m *Manager) DisableForServer(ctx context.Context, serverID string) error {
	if m == nil || m.store == nil || strings.TrimSpace(serverID) == "" {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}

	m.mu.Lock()
	delete(m.activeServers, serverID)
	m.mu.Unlock()

	tunnels, err := m.store.ListTunnelsByServerID(serverID)
	if err != nil {
		return err
	}

	affectedAgents := make(map[string]struct{})
	client := m.Playit()
	for _, t := range tunnels {
		if t.AgentID != nil && strings.TrimSpace(*t.AgentID) != "" {
			aid := strings.TrimSpace(*t.AgentID)
			affectedAgents[aid] = struct{}{}
			if strings.TrimSpace(t.PlayitTunnelID) != "" {
				if agent, aErr := m.store.GetPlayitAgent(aid); aErr == nil && agent != nil && strings.TrimSpace(agent.Secret) != "" {
					if delErr := client.DeleteTunnel(ctx, agent.Secret, t.PlayitTunnelID); delErr != nil {
						logging.Component("tunnel").Warn("best-effort Playit tunnel delete failed", "server_id", serverID, "agent_id", aid, "playit_tunnel_id", t.PlayitTunnelID, "error", delErr)
					}
				}
			}
		}
		m.DeleteRuntime(t.ID)
		_ = m.store.DeleteTunnel(t.ID)
	}

	if srv, srvErr := m.store.GetServerByID(serverID); srvErr == nil && srv != nil {
		m.SyncServerTunnel(ctx, srv, domain.TunnelProviderPlayit, false, "", srv.Port)
	}

	for aid := range affectedAgents {
		if !m.hasActiveServerForAgent(aid) {
			m.stopAgentRuntime(aid)
		}
	}

	return nil
}

// DeleteForServer stops and deletes all tunnels attached to the given server,
// freeing Playit tunnel slots while preserving shared Playit agents.
func (m *Manager) DeleteForServer(serverID string) {
	if m == nil || m.store == nil || strings.TrimSpace(serverID) == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	_ = m.DisableForServer(ctx, serverID)
}

// StartAutoStart launches enabled standalone tunnels with auto_start=true.
// Tunnels bound to a server follow that server's start/stop lifecycle automatically.
func (m *Manager) StartAutoStart(ctx context.Context) {
	if m == nil || m.store == nil {
		return
	}
	tunnels, err := m.store.ListAutoStartTunnels()
	if err != nil {
		logging.Component("tunnel").Warn("failed to list auto-start tunnels", "error", err)
		return
	}
	for _, t := range tunnels {
		if ctx != nil && ctx.Err() != nil {
			return
		}
		if t.ServerID != nil && strings.TrimSpace(*t.ServerID) != "" {
			continue
		}
		if _, err := m.Start(t.ID); err != nil {
			logging.Component("tunnel").Warn("auto-start tunnel failed", "id", t.ID, "name", t.Name, "error", err)
		}
	}
}

// StartForServer starts all enabled tunnels attached to the given server.
func (m *Manager) StartForServer(serverID string) {
	if m == nil || m.store == nil || strings.TrimSpace(serverID) == "" {
		return
	}
	m.mu.Lock()
	m.activeServers[serverID] = true
	m.mu.Unlock()

	tunnels, err := m.store.ListTunnelsByServerID(serverID)
	if err != nil {
		logging.Component("tunnel").Warn("failed to list server tunnels", "server", serverID, "error", err)
		return
	}
	for _, t := range tunnels {
		if !t.Enabled {
			continue
		}
		if t.AgentID != nil && strings.TrimSpace(*t.AgentID) != "" {
			aid := strings.TrimSpace(*t.AgentID)
			if _, err := m.StartAgent(aid); err != nil {
				logging.Component("tunnel").Warn("failed to start Playit agent for server", "agent_id", aid, "server", serverID, "error", err)
			}
			if strings.TrimSpace(t.Hostname) == "" {
				go m.syncAgentTunnelPublicAddress(t, aid)
			}
			continue
		}
		if t.Provider == domain.TunnelProviderPlayit && !t.HasSecret && strings.TrimSpace(t.Secret) == "" {
			continue
		}
		if _, err := m.Start(t.ID); err != nil {
			logging.Component("tunnel").Warn("failed to start server tunnel", "id", t.ID, "name", t.Name, "server", serverID, "error", err)
		}
	}
}

func (m *Manager) syncAgentTunnelPublicAddress(t domain.Tunnel, agentID string) {
	if m == nil || m.store == nil {
		return
	}
	agent, err := m.store.GetPlayitAgent(agentID)
	if err != nil || agent == nil || strings.TrimSpace(agent.Secret) == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	addr, err := m.Playit().ResolvePublicAddress(ctx, agent.Secret, t.LocalPort)
	if err != nil || strings.TrimSpace(addr) == "" {
		return
	}
	if stored, err := m.store.GetTunnel(t.ID); err == nil && stored != nil && strings.TrimSpace(stored.Hostname) == "" {
		stored.Hostname = strings.TrimSpace(addr)
		_ = m.store.UpdateTunnel(stored, false)
	}
}

// StopForServer stops all running tunnels attached to the given server.
func (m *Manager) StopForServer(serverID string) {
	if m == nil || m.store == nil || strings.TrimSpace(serverID) == "" {
		return
	}
	m.mu.Lock()
	delete(m.activeServers, serverID)
	m.mu.Unlock()

	tunnels, err := m.store.ListTunnelsByServerID(serverID)
	if err != nil {
		return
	}
	affectedAgents := make(map[string]struct{})
	for _, t := range tunnels {
		if t.AgentID != nil && strings.TrimSpace(*t.AgentID) != "" {
			affectedAgents[strings.TrimSpace(*t.AgentID)] = struct{}{}
			continue
		}
		m.stopRuntime(t.ID)
	}

	for aid := range affectedAgents {
		if !m.hasActiveServerForAgent(aid) {
			m.stopAgentRuntime(aid)
		}
	}
}

// HandleServerEvent automatically starts or stops server-attached tunnels on server lifecycle transitions.
func (m *Manager) HandleServerEvent(event, serverID string) {
	if m == nil || strings.TrimSpace(serverID) == "" {
		return
	}
	switch event {
	case domain.WebhookEventServerStarted:
		go m.StartForServer(serverID)
	case domain.WebhookEventServerStopped, domain.WebhookEventServerCrashed:
		go m.StopForServer(serverID)
	}
}

// Shutdown cleanly stops all running tunnel and shared agent processes.
func (m *Manager) Shutdown(ctx context.Context) error {
	if m == nil {
		return nil
	}
	m.mu.RLock()
	ids := make([]string, 0, len(m.runtimes))
	for id := range m.runtimes {
		ids = append(ids, id)
	}
	agentIDs := make([]string, 0, len(m.agentRuntimes))
	for id := range m.agentRuntimes {
		agentIDs = append(agentIDs, id)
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
	for _, id := range agentIDs {
		wg.Add(1)
		go func(aid string) {
			defer wg.Done()
			m.stopAgentRuntime(aid)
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

func (m *Manager) syncPlayitPublicAddress(ctx context.Context, rt *tunnelRuntime, proc Process, effective domain.Tunnel) {
	delays := []time.Duration{
		200 * time.Millisecond,
		3 * time.Second,
		10 * time.Second,
		30 * time.Second,
	}
	client := m.Playit()
	triedEnsure := false
	loggedStatus := false

	for attempt := 0; ; attempt++ {
		delay := delays[len(delays)-1]
		if attempt < len(delays) {
			delay = delays[attempt]
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}

		m.mu.RLock()
		stillActive := rt.proc == proc && rt.status == domain.TunnelStatusRunning
		existingAddr := strings.TrimSpace(rt.publicAddress)
		m.mu.RUnlock()
		if !stillActive || existingAddr != "" {
			return
		}

		reqCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		rd, err := client.GetRunData(reqCtx, effective.Secret)
		if err != nil {
			cancel()
			continue
		}

		if !loggedStatus && rd.AccountStatus != "" && rd.AccountStatus != "ready" {
			loggedStatus = true
			rt.logs.Append("[naviserver] Playit.gg account status: " + rd.AccountStatus + " (check https://playit.gg/account/tunnels)")
		}

		addr := pickPlayitPublicAddress(rd.Tunnels, effective.LocalPort)
		if addr == "" && !triedEnsure && len(rd.Tunnels) == 0 && len(rd.Pending) == 0 {
			triedEnsure = true
			proto := "tcp"
			localIP := "127.0.0.1"
			tunnelType := ""
			if effective.ServerID != nil && m.store != nil {
				if srv, srvErr := m.store.GetServerByID(*effective.ServerID); srvErr == nil && srv != nil {
					proto = m.ProtocolForServer(reqCtx, srv)
					localIP = m.LocalIPForServer(reqCtx, srv)
					tunnelType = m.PlayitTunnelTypeForServer(reqCtx, srv)
				}
			}
			ensured, ensureErr := client.EnsureTunnelWithSpec(reqCtx, effective.Secret, localIP, effective.LocalPort, proto, tunnelType, effective.Name)
			if ensureErr != nil {
				rt.logs.Append("[naviserver] Playit.gg tunnel auto-create note: " + ensureErr.Error())
			} else if ensured != nil {
				addr = ensured.PublicAddress()
			}
		}
		cancel()

		addr = strings.TrimSpace(addr)
		if addr == "" {
			continue
		}

		m.mu.Lock()
		if rt.proc == proc && rt.status == domain.TunnelStatusRunning {
			rt.publicAddress = addr
			rt.logs.Append("[naviserver] Playit.gg public address detected: " + addr)
			logging.Component("tunnel").Info("Playit.gg public address detected", "id", effective.ID, "name", effective.Name, "address", addr)
		}
		m.mu.Unlock()

		if m.store != nil && strings.TrimSpace(effective.Hostname) == "" {
			if stored, err := m.store.GetTunnel(effective.ID); err == nil && stored != nil && strings.TrimSpace(stored.Hostname) == "" {
				stored.Hostname = addr
				_ = m.store.UpdateTunnel(stored, false)
			}
		}
		return
	}
}

func pickPlayitPublicAddress(tunnels []PlayitAgentTunnel, localPort int) string {
	var fallback string
	for _, t := range tunnels {
		addr := t.PublicAddress()
		if addr == "" {
			continue
		}
		if localPort > 0 && t.LocalPort == localPort {
			return addr
		}
		if fallback == "" {
			fallback = addr
		}
	}
	return fallback
}
