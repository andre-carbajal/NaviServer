package runner

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	sdk "github.com/andre-carbajal/NaviServer/plugin-sdk"
	"io"
	"naviserver/internal/jvm"
	"naviserver/internal/logging"
	"naviserver/internal/plugins"
	"naviserver/internal/runner/strategy"
	"naviserver/internal/server"
	"naviserver/internal/storage"
	"naviserver/internal/ws"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"naviserver/internal/domain"

	"github.com/andre-carbajal/go-mcstatus"
	"github.com/shirou/gopsutil/v3/process"
)

type Supervisor struct {
	Plugins              *plugins.Manager
	RuntimesPath         string
	instances            sync.Map
	endpointReservations map[string][]sdk.Endpoint
	Store                *storage.GormStore
	JVM                  *jvm.Manager
	HubManager           *ws.HubManager
	ServersPath          string
	OnEvent              func(event, serverID string, data map[string]any)
	processes            map[string]*ActiveProcess
	mu                   sync.Mutex
	statsHistory         map[string]*statsRingBuffer
	statsMu              sync.RWMutex
}

const StatsHistoryCapacity = 120

type statsRingBuffer struct {
	samples []domain.ServerStatsSample
	head    int
	count   int
	cap     int
}

func newStatsRingBuffer(capacity int) *statsRingBuffer {
	if capacity <= 0 {
		capacity = StatsHistoryCapacity
	}
	return &statsRingBuffer{
		samples: make([]domain.ServerStatsSample, capacity),
		cap:     capacity,
	}
}

func (b *statsRingBuffer) add(sample domain.ServerStatsSample) {
	if b.count < b.cap {
		b.samples[(b.head+b.count)%b.cap] = sample
		b.count++
		return
	}
	b.samples[b.head] = sample
	b.head = (b.head + 1) % b.cap
}

func (b *statsRingBuffer) list() []domain.ServerStatsSample {
	if b == nil || b.count == 0 {
		return []domain.ServerStatsSample{}
	}
	out := make([]domain.ServerStatsSample, b.count)
	for i := 0; i < b.count; i++ {
		out[i] = b.samples[(b.head+i)%b.cap]
	}
	return out
}

type ActiveProcess struct {
	StopCommand   string
	StopTimeout   time.Duration
	Cmd           *exec.Cmd
	Stdin         io.WriteCloser
	Cancel        context.CancelFunc
	StartedAt     time.Time
	Done          chan struct{}
	stopRequested bool
	killRequested bool
}

const (
	gracefulShutdownTimeout = 45 * time.Second
	processKillWaitTimeout  = 5 * time.Second
	processPollInterval     = 250 * time.Millisecond
)

func NewSupervisor(store *storage.GormStore, jvm *jvm.Manager, hubManager *ws.HubManager, serversPath string) *Supervisor {
	return &Supervisor{
		Store:        store,
		JVM:          jvm,
		HubManager:   hubManager,
		ServersPath:  serversPath,
		processes:    make(map[string]*ActiveProcess),
		statsHistory: make(map[string]*statsRingBuffer),
	}
}

func (s *Supervisor) RecordStatsSample(serverID string, sample domain.ServerStatsSample) {
	if s == nil || serverID == "" {
		return
	}
	if sample.Timestamp.IsZero() {
		sample.Timestamp = time.Now().UTC()
	}
	s.statsMu.Lock()
	defer s.statsMu.Unlock()
	if s.statsHistory == nil {
		s.statsHistory = make(map[string]*statsRingBuffer)
	}
	buf, ok := s.statsHistory[serverID]
	if !ok {
		buf = newStatsRingBuffer(StatsHistoryCapacity)
		s.statsHistory[serverID] = buf
	}
	buf.add(sample)
}

func (s *Supervisor) GetServerStatsHistory(serverID string) []domain.ServerStatsSample {
	if s == nil || serverID == "" {
		return []domain.ServerStatsSample{}
	}
	s.statsMu.RLock()
	defer s.statsMu.RUnlock()
	buf, ok := s.statsHistory[serverID]
	if !ok {
		return []domain.ServerStatsSample{}
	}
	return buf.list()
}

func (s *Supervisor) ClearServerStatsHistory(serverID string) {
	if s == nil || serverID == "" {
		return
	}
	s.statsMu.Lock()
	defer s.statsMu.Unlock()
	delete(s.statsHistory, serverID)
}

func (s *Supervisor) recordStatsSnapshot(serverID string, stats *domain.ServerStats) {
	if s == nil || stats == nil || serverID == "" {
		return
	}
	var diskBytes uint64
	if stats.Disk > 0 {
		diskBytes = uint64(stats.Disk)
	}
	s.RecordStatsSample(serverID, domain.ServerStatsSample{
		Timestamp:     time.Now().UTC(),
		CPUPercent:    stats.CPU,
		MemoryBytes:   stats.RAM,
		DiskBytes:     diskBytes,
		PlayersOnline: stats.OnlinePlayers,
		PlayersMax:    stats.MaxPlayers,
	})
}

func (s *Supervisor) IsRunning(serverID string) bool {
	if s == nil {
		return false
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	_, exists := s.processes[serverID]
	return exists
}

func (s *Supervisor) activeServerIDs() []string {
	s.mu.Lock()
	defer s.mu.Unlock()

	ids := make([]string, 0, len(s.processes))
	for id := range s.processes {
		ids = append(ids, id)
	}
	return ids
}

func (s *Supervisor) hasActiveProcesses() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.processes) > 0
}

func (s *Supervisor) waitForProcesses(ctx context.Context) bool {
	if !s.hasActiveProcesses() {
		return true
	}

	ticker := time.NewTicker(processPollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return false
		case <-ticker.C:
			if !s.hasActiveProcesses() {
				return true
			}
		}
	}
}

func (s *Supervisor) waitForServerToStop(serverID string, timeout time.Duration) bool {
	if !s.IsRunning(serverID) {
		return true
	}

	timer := time.NewTimer(timeout)
	defer timer.Stop()
	ticker := time.NewTicker(processPollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-timer.C:
			return false
		case <-ticker.C:
			if !s.IsRunning(serverID) {
				return true
			}
		}
	}
}

// Shutdown asks every active server to stop cleanly, then forcefully terminates
// only the processes that did not exit before the shutdown deadline.
func (s *Supervisor) Shutdown(ctx context.Context) error {
	if s == nil {
		return nil
	}

	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, gracefulShutdownTimeout)
		defer cancel()
	}

	serverIDs := s.activeServerIDs()
	if len(serverIDs) == 0 {
		return nil
	}

	var shutdownErrors []error
	for _, id := range serverIDs {
		if err := s.requestStop(id, 0); err != nil {
			shutdownErrors = append(shutdownErrors, fmt.Errorf("stop server %s: %w", id, err))
		}
	}

	if !s.waitForProcesses(ctx) {
		for _, id := range s.activeServerIDs() {
			if err := s.KillServer(id); err != nil {
				shutdownErrors = append(shutdownErrors, fmt.Errorf("kill server %s: %w", id, err))
			}
		}
	}

	if s.hasActiveProcesses() {
		shutdownErrors = append(shutdownErrors, errors.New("some server processes did not stop"))
	}

	return errors.Join(shutdownErrors...)
}

func (s *Supervisor) checkJavaEULA(serverID string, srv *domain.Server) error {
	checkJavaEULA := s.Plugins == nil
	if s.Plugins != nil && srv.PluginID != "" {
		_, pluginErr := s.Plugins.Get(srv.PluginID)
		checkJavaEULA = pluginErr == nil
	}
	if !server.IsJavaServer(srv) || !checkJavaEULA {
		return nil
	}
	accepted, err := server.NewManager(s.ServersPath, s.Store, nil).JavaEULAAccepted(serverID)
	if err != nil {
		return fmt.Errorf("check Minecraft EULA: %w", err)
	}
	if !accepted {
		return server.ErrJavaEULARequired
	}
	return nil
}

type startPlan struct {
	cmd                     *exec.Cmd
	stopCommand             string
	stopTimeout             time.Duration
	readyPattern            string
	readiness               *regexp.Regexp
	readinessTimeoutSeconds int
}

func (s *Supervisor) StartServer(serverID string) error {
	release, err := s.acquireInstance(serverID)
	if err != nil {
		return err
	}
	defer release()

	srv, absServerDir, err := s.preflightStartServer(serverID)
	if err != nil {
		return err
	}

	plan, err := s.buildStartPlan(srv, absServerDir)
	if err != nil {
		return err
	}

	endpoints := srv.Endpoints
	if len(endpoints) == 0 && s.Plugins == nil {
		endpoints = []sdk.Endpoint{{Name: "legacy", Protocol: "tcp", Port: srv.Port}}
	}
	releaseEndpoints, err := s.reserveEndpoints(serverID, endpoints)
	if err != nil {
		return err
	}
	launched := false
	defer func() {
		if !launched {
			releaseEndpoints()
		}
	}()

	hub := s.HubManager.GetHub(serverID)
	activeProc, ready, err := s.launchProcess(serverID, srv, plan, hub)
	if err != nil {
		return err
	}
	launched = true

	if plan.readyPattern != "" {
		return s.awaitReadiness(serverID, srv, plan, ready, activeProc.Done)
	}

	return nil
}

func (s *Supervisor) preflightStartServer(serverID string) (*domain.Server, string, error) {
	if s.IsRunning(serverID) {
		return nil, "", fmt.Errorf("server is already running")
	}

	srv, err := s.Store.GetServerByID(serverID)
	if err != nil {
		return nil, "", err
	}
	if srv == nil {
		return nil, "", fmt.Errorf("server not found")
	}
	if err := s.checkJavaEULA(serverID, srv); err != nil {
		return nil, "", err
	}

	folderName := srv.FolderName
	if folderName == "" {
		folderName = srv.ID
	}

	serverDir := filepath.Join(s.ServersPath, folderName)
	absServerDir, err := filepath.Abs(serverDir)
	if err != nil {
		return nil, "", fmt.Errorf("error getting absolute path for server: %w", err)
	}
	return srv, absServerDir, nil
}

func (s *Supervisor) buildStartPlan(srv *domain.Server, absServerDir string) (*startPlan, error) {
	plan := &startPlan{stopCommand: "stop"}
	if s.Plugins != nil {
		if srv.PluginID == "" {
			return nil, fmt.Errorf("server is not associated with a game plugin")
		}
		execution, err := s.pluginCommand(srv, absServerDir)
		if err != nil {
			return nil, err
		}
		plan.cmd = execution.Command
		plan.stopCommand = execution.Stop.Command
		plan.stopTimeout = time.Duration(execution.Stop.TimeoutSeconds) * time.Second
		plan.readyPattern = execution.ReadyPattern
		plan.readinessTimeoutSeconds = execution.ReadinessTimeoutSeconds
	} else {
		cmd, err := s.prepareLegacyCommand(srv, absServerDir)
		if err != nil {
			return nil, err
		}
		plan.cmd = cmd
	}

	if plan.readyPattern != "" {
		readiness, err := regexp.Compile(plan.readyPattern)
		if err != nil {
			return nil, fmt.Errorf("invalid plugin readiness pattern: %w", err)
		}
		plan.readiness = readiness
	}

	return plan, nil
}

func (s *Supervisor) prepareLegacyCommand(srv *domain.Server, absServerDir string) (*exec.Cmd, error) {
	if err := checkPortAvailable(srv.Port); err != nil {
		logging.Component("server").Info("port is busy, allocating a new one", "id", srv.ID, "name", srv.Name, "port", srv.Port)
		newPort, err := server.AllocatePort(s.Store)
		if err != nil {
			return nil, fmt.Errorf("failed to allocate new port: %w", err)
		}

		if err := s.Store.UpdateServerPort(srv.ID, newPort); err != nil {
			return nil, fmt.Errorf("failed to update server port in database: %w", err)
		}
		srv.Port = newPort
		logging.Component("server").Info("reassigned server port", "id", srv.ID, "name", srv.Name, "port", newPort)
	}

	configFile := filepath.Join(absServerDir, "server.properties")
	if err := ensurePortInProperties(configFile, srv.Port); err != nil {
		logging.Component("server").Warn("could not update server.properties", "id", srv.ID, "error", err)
	}

	javaVersion := jvm.ResolveJavaVersion(srv.Version, srv.JavaVersion)
	javaPath, err := s.JVM.EnsureJava(javaVersion)
	if err != nil {
		return nil, fmt.Errorf("error preparing Java: %w", err)
	}

	return strategy.GetRunner(srv.Loader).BuildCommand(javaPath, absServerDir, srv.RAM, srv.CustomArgs)
}

func (s *Supervisor) launchProcess(serverID string, srv *domain.Server, plan *startPlan, hub *ws.Hub) (*ActiveProcess, chan struct{}, error) {
	cmd := plan.cmd
	prepareCommand(cmd)

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, nil, err
	}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, nil, err
	}

	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, nil, err
	}

	ctx, cancel := context.WithCancel(context.Background())

	ready := make(chan struct{})
	var readyOnce sync.Once
	go func() {
		scanner := bufio.NewScanner(stdout)
		for scanner.Scan() {
			select {
			case <-ctx.Done():
				return
			default:
				text := scanner.Text()
				if plan.readiness != nil && plan.readiness.MatchString(text) {
					readyOnce.Do(func() { close(ready) })
				}
				hub.Broadcast([]byte(text))
			}
		}
	}()

	go func() {
		scanner := bufio.NewScanner(stderr)
		for scanner.Scan() {
			select {
			case <-ctx.Done():
				return
			default:
				text := scanner.Text()
				hub.Broadcast([]byte(text))
			}
		}
	}()

	if err := cmd.Start(); err != nil {
		cancel()
		return nil, nil, fmt.Errorf("failed to start: %w", err)
	}

	initialStatus := "RUNNING"
	if plan.readyPattern != "" {
		initialStatus = "STARTING"
	}
	if err := s.Store.UpdateStatus(serverID, initialStatus); err != nil {
		cancel()
		if killErr := cmd.Process.Kill(); killErr != nil {
			logging.Component("server").Warn("could not clean up process after status update failure", "id", serverID, "error", killErr)
		}
		_ = cmd.Wait()
		return nil, nil, fmt.Errorf("could not update status to RUNNING: %w", err)
	}

	commands := hub.StartCommandSession()
	go func() {
		defer hub.StopCommandSession(commands)
		for {
			select {
			case <-ctx.Done():
				return
			case command := <-commands:
				if _, err := stdin.Write(command); err != nil {
					return
				}
			}
		}
	}()

	done := make(chan struct{})
	activeProc := &ActiveProcess{
		StopCommand: plan.stopCommand,
		StopTimeout: plan.stopTimeout,
		Cmd:         cmd,
		Stdin:       stdin,
		Cancel:      cancel,
		StartedAt:   time.Now(),
		Done:        done,
	}
	s.mu.Lock()
	s.processes[serverID] = activeProc
	s.mu.Unlock()

	logging.Component("server").Info("server process started", "id", serverID, "name", srv.Name, "port", srv.Port, "status", initialStatus)
	if s.OnEvent != nil && plan.readyPattern == "" {
		s.OnEvent(domain.WebhookEventServerStarted, serverID, map[string]any{
			"server_name": srv.Name,
		})
	}

	go s.monitorProcess(serverID, srv.Name, activeProc, cmd, cancel, hub, commands)

	return activeProc, ready, nil
}

func (s *Supervisor) monitorProcess(id, serverName string, proc *ActiveProcess, cmd *exec.Cmd, cancelFunc context.CancelFunc, hub *ws.Hub, commands <-chan []byte) {
	err := cmd.Wait()
	hub.StopCommandSession(commands)
	cancelFunc()

	s.mu.Lock()
	requestedStop := proc.stopRequested || proc.killRequested
	delete(s.processes, id)
	delete(s.endpointReservations, id)
	s.mu.Unlock()

	exitCode := 0
	if err != nil {
		if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
			exitCode = exitErr.ExitCode()
		} else {
			logging.Component("server").Warn("server process exited with unexpected error", "id", id, "name", serverName, "error", err)
		}
	}

	if err != nil && !requestedStop {
		logging.Component("server").Error("server crashed", "id", id, "name", serverName, "exit_code", exitCode, "error", err)
	} else {
		logging.Component("server").Info("server stopped", "id", id, "name", serverName, "exit_code", exitCode)
	}

	if uerr := s.Store.UpdateStatus(id, "STOPPED"); uerr != nil {
		logging.Component("server").Warn("could not update status to STOPPED", "id", id, "error", uerr)
	}
	if s.OnEvent != nil {
		if err != nil && !requestedStop {
			s.OnEvent(domain.WebhookEventServerCrashed, id, map[string]any{
				"server_name": serverName,
				"exit_code":   exitCode,
				"error":       err.Error(),
			})
		} else {
			s.OnEvent(domain.WebhookEventServerStopped, id, map[string]any{
				"server_name": serverName,
				"exit_code":   exitCode,
			})
		}
	}
	close(proc.Done)
}

func (s *Supervisor) awaitReadiness(serverID string, srv *domain.Server, plan *startPlan, ready <-chan struct{}, done <-chan struct{}) error {
	markReady := func() error {
		s.mu.Lock()
		defer s.mu.Unlock()
		active := s.processes[serverID]
		if active == nil || active.stopRequested || active.killRequested {
			return fmt.Errorf("server stopped before becoming ready")
		}
		if err := s.Store.UpdateStatus(serverID, "RUNNING"); err != nil {
			return err
		}
		logging.Component("server").Info("server ready", "id", serverID, "name", srv.Name, "port", srv.Port)
		if s.OnEvent != nil {
			s.OnEvent(domain.WebhookEventServerStarted, serverID, map[string]any{
				"server_name": srv.Name,
			})
		}
		return nil
	}
	if plan.readinessTimeoutSeconds > 0 {
		timer := time.NewTimer(time.Duration(plan.readinessTimeoutSeconds) * time.Second)
		defer timer.Stop()
		select {
		case <-ready:
			if err := markReady(); err != nil {
				_ = s.requestStop(serverID, gracefulShutdownTimeout)
				return fmt.Errorf("server reported readiness but status could not be updated: %w", err)
			}
		case <-done:
			return fmt.Errorf("server exited before becoming ready")
		case <-timer.C:
			select {
			case <-ready:
				if err := markReady(); err != nil {
					return fmt.Errorf("server stopped before becoming ready: %w", err)
				}
				return nil
			case <-done:
				return fmt.Errorf("server exited before becoming ready")
			default:
			}
			_ = s.requestStop(serverID, gracefulShutdownTimeout)
			return fmt.Errorf("server readiness timed out after %d seconds", plan.readinessTimeoutSeconds)
		}
	} else {
		go func() {
			select {
			case <-ready:
				_ = markReady()
			case <-done:
			}
		}()
	}
	return nil
}

func (s *Supervisor) StopServer(serverID string) error {
	return s.requestStop(serverID, gracefulShutdownTimeout)
}

func (s *Supervisor) requestStop(serverID string, fallbackTimeout time.Duration) error {
	s.mu.Lock()
	proc, exists := s.processes[serverID]
	if !exists {
		s.mu.Unlock()
		return fmt.Errorf("server is not running")
	}
	if proc.stopRequested || proc.killRequested {
		s.mu.Unlock()
		return nil
	}
	proc.stopRequested = true
	s.mu.Unlock()

	if err := s.Store.UpdateStatus(serverID, "STOPPING"); err != nil {
		logging.Component("server").Warn("could not update status to STOPPING", "id", serverID, "error", err)
	}

	if proc.Stdin == nil {
		stopErr := fmt.Errorf("server process stdin is not available")
		if killErr := s.forceKillProcess(serverID, proc); killErr != nil {
			return errors.Join(stopErr, killErr)
		}
		logging.Component("server").Warn("server process stdin unavailable; forced termination", "id", serverID)
		return nil
	}

	if _, err := io.WriteString(proc.Stdin, stopCommand(proc)+"\n"); err != nil {
		if killErr := s.forceKillProcess(serverID, proc); killErr != nil {
			return errors.Join(err, killErr)
		}
		logging.Component("server").Warn("could not send stop command; forced termination", "id", serverID, "error", err)
		return nil
	}

	if fallbackTimeout > 0 {
		if proc.StopTimeout > 0 {
			fallbackTimeout = proc.StopTimeout
		}
		s.watchStopTimeout(serverID, proc, fallbackTimeout)
	}

	return nil
}

func (s *Supervisor) watchStopTimeout(serverID string, proc *ActiveProcess, timeout time.Duration) {
	go func() {
		timer := time.NewTimer(timeout)
		defer timer.Stop()

		select {
		case <-proc.Done:
			return
		case <-timer.C:
			if err := s.forceKillProcess(serverID, proc); err != nil {
				logging.Component("server").Warn("failed to force stop server after graceful shutdown timeout", "id", serverID, "error", err)
			}
		}
	}()
}

func (s *Supervisor) forceKillProcess(serverID string, proc *ActiveProcess) error {
	s.mu.Lock()
	current, exists := s.processes[serverID]
	if !exists || current != proc {
		s.mu.Unlock()
		return nil
	}
	if proc.killRequested {
		s.mu.Unlock()
		return s.waitForProcessDone(proc)
	}
	proc.killRequested = true
	proc.stopRequested = true
	s.mu.Unlock()

	if err := s.Store.UpdateStatus(serverID, "STOPPING"); err != nil {
		logging.Component("server").Warn("could not update status to STOPPING", "id", serverID, "error", err)
	}

	var killErrors []error
	if proc.Cancel != nil {
		proc.Cancel()
	}

	if proc.Cmd == nil || proc.Cmd.Process == nil {
		killErrors = append(killErrors, fmt.Errorf("server process is not available"))
	} else if err := proc.Cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		killErrors = append(killErrors, fmt.Errorf("failed to kill server process: %w", err))
	}

	if err := s.waitForProcessDone(proc); err != nil {
		killErrors = append(killErrors, err)
	}
	return errors.Join(killErrors...)
}

func (s *Supervisor) waitForProcessDone(proc *ActiveProcess) error {
	if proc.Done == nil {
		return nil
	}

	timer := time.NewTimer(processKillWaitTimeout)
	defer timer.Stop()

	select {
	case <-proc.Done:
		return nil
	case <-timer.C:
		return fmt.Errorf("timed out waiting for server process to stop")
	}
}

func (s *Supervisor) RestartServer(serverID string) error {
	return s.restartServerWithTimeout(serverID, gracefulShutdownTimeout)
}

func (s *Supervisor) restartServerWithTimeout(serverID string, timeout time.Duration) error {
	if !s.IsRunning(serverID) {
		return s.StartServer(serverID)
	}
	srv, err := s.Store.GetServerByID(serverID)
	if err != nil {
		return err
	}
	if srv != nil {
		if err := s.checkJavaEULA(serverID, srv); err != nil {
			return err
		}
	}

	if err := s.requestStop(serverID, 0); err != nil {
		return err
	}

	if !s.waitForServerToStop(serverID, timeout) {
		if err := s.KillServer(serverID); err != nil && s.IsRunning(serverID) {
			return fmt.Errorf("timeout waiting for server to stop before restart: %w", err)
		}
		if !s.waitForServerToStop(serverID, processKillWaitTimeout) {
			return fmt.Errorf("timeout waiting for server to stop before restart")
		}
	}

	return s.StartServer(serverID)
}

func (s *Supervisor) KillServer(serverID string) error {
	s.mu.Lock()
	proc, exists := s.processes[serverID]
	s.mu.Unlock()

	if !exists {
		return fmt.Errorf("server is not running")
	}

	return s.forceKillProcess(serverID, proc)
}

func (s *Supervisor) SendCommand(serverID, cmd string) error {
	s.mu.Lock()
	proc, exists := s.processes[serverID]
	s.mu.Unlock()

	if !exists {
		return fmt.Errorf("server is not running")
	}

	_, err := io.WriteString(proc.Stdin, cmd+"\n")
	return err
}

func (s *Supervisor) GetServerStats(serverID string) (*domain.ServerStats, error) {
	s.mu.Lock()
	proc, exists := s.processes[serverID]
	s.mu.Unlock()

	stats := &domain.ServerStats{
		CPU:     0,
		RAM:     0,
		Disk:    0,
		Players: []domain.Player{},
	}

	srv, err := s.Store.GetServerByID(serverID)
	if err == nil && srv != nil {
		folderName := srv.FolderName
		if folderName == "" {
			folderName = srv.ID
		}
		serverDir := filepath.Join(s.ServersPath, folderName)
		var size int64
		_ = filepath.Walk(serverDir, func(_ string, info os.FileInfo, err error) error {
			if err == nil && !info.IsDir() {
				size += info.Size()
			}
			return nil
		})
		stats.Disk = size
	}

	if !exists {
		if s.Plugins == nil && srv != nil && srv.Status == "RUNNING" {
			mcServer, err := mcstatus.NewJavaServer(fmt.Sprintf("127.0.0.1:%d", srv.Port))
			if err == nil {
				status, err := mcServer.Status()
				if err == nil {
					if s, ok := status.(*mcstatus.JavaStatusResponse); ok {
						stats.OnlinePlayers = s.Players.Online
						stats.MaxPlayers = s.Players.Max
						players := make([]domain.Player, 0, len(s.Players.Sample))
						for _, player := range s.Players.Sample {
							players = append(players, domain.Player{
								Name: player.Name,
								ID:   player.ID,
							})
						}
						stats.Players = players
					}
				}
			}
		}
		s.recordStatsSnapshot(serverID, stats)
		return stats, nil
	}

	if proc.Cmd != nil && proc.Cmd.Process != nil {
		p, err := process.NewProcess(int32(proc.Cmd.Process.Pid))
		if err == nil {
			if cpu, err := p.CPUPercent(); err == nil {
				stats.CPU = cpu
			}
			if mem, err := p.MemoryInfo(); err == nil {
				stats.RAM = mem.RSS
			}
		}
	}

	if !proc.StartedAt.IsZero() {
		stats.UptimeSeconds = int64(time.Since(proc.StartedAt).Seconds())
	}

	if s.Plugins != nil && srv != nil && srv.PluginID != "" {
		s.pluginMetrics(srv, stats)
	} else {
		mcServer, err := mcstatus.NewJavaServer(fmt.Sprintf("127.0.0.1:%d", srv.Port))
		if err == nil {
			status, err := mcServer.Status()
			if err == nil {
				if s, ok := status.(*mcstatus.JavaStatusResponse); ok {
					stats.OnlinePlayers = s.Players.Online
					stats.MaxPlayers = s.Players.Max
					players := make([]domain.Player, 0, len(s.Players.Sample))
					for _, player := range s.Players.Sample {
						players = append(players, domain.Player{
							Name: player.Name,
							ID:   player.ID,
						})
					}
					stats.Players = players
				}
			}
		}

	}
	s.recordStatsSnapshot(serverID, stats)
	return stats, nil
}

func (s *Supervisor) GetAllServerStats() (map[string]domain.ServerStats, error) {
	servers, err := s.Store.ListServers()
	if err != nil {
		return nil, err
	}

	result := make(map[string]domain.ServerStats)

	for _, srv := range servers {
		stats, err := s.GetServerStats(srv.ID)
		if err == nil && stats != nil {
			result[srv.ID] = *stats
		} else {
			result[srv.ID] = domain.ServerStats{}
		}
	}

	return result, nil
}

func (s *Supervisor) ResetRunningStates() error {
	servers, err := s.Store.ListServers()
	if err != nil {
		return err
	}

	for _, srv := range servers {
		if srv.Status == "RUNNING" || srv.Status == "STARTING" || srv.Status == "STOPPING" {
			if err := s.Store.UpdateStatus(srv.ID, "STOPPED"); err != nil {
				logging.Component("server").Error("failed to reset status for server", "id", srv.ID, "name", srv.Name, "error", err)
			} else {
				logging.Component("server").Info("reset server status to STOPPED", "id", srv.ID, "name", srv.Name)
			}
		}
	}
	return nil
}

func ensurePortInProperties(path string, port int) error {
	props := make(map[string]string)
	var lines []string

	if file, err := os.Open(path); err == nil {
		scanner := bufio.NewScanner(file)
		for scanner.Scan() {
			line := scanner.Text()
			lines = append(lines, line)

			if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "#") {
				continue
			}
			parts := strings.SplitN(line, "=", 2)
			if len(parts) == 2 {
				key := strings.TrimSpace(parts[0])
				val := strings.TrimSpace(parts[1])
				props[key] = val
			}
		}
		file.Close()
	}

	portStr := fmt.Sprintf("%d", port)
	if currentVal, ok := props["server-port"]; ok && currentVal == portStr {
		return nil
	}

	var newContent []string
	portUpdated := false

	for _, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "server-port=") || strings.HasPrefix(strings.TrimSpace(line), "server-port =") {
			newContent = append(newContent, fmt.Sprintf("server-port=%s", portStr))
			portUpdated = true
		} else {
			newContent = append(newContent, line)
		}
	}

	if !portUpdated {
		newContent = append(newContent, fmt.Sprintf("server-port=%s", portStr))
	}

	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()

	writer := bufio.NewWriter(file)
	for _, line := range newContent {
		writer.WriteString(line + "\n")
	}
	return writer.Flush()
}

func checkPortAvailable(port int) error {
	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
	if err != nil {
		return fmt.Errorf("port %d is not available: %w", port, err)
	}
	_ = ln.Close()
	return nil
}
