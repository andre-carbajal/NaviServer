package runner

import (
	"context"
	"encoding/json"
	"fmt"
	sdk "github.com/andre-carbajal/NaviServer/plugin-sdk"
	"math"
	"naviserver/internal/containerexec"
	"naviserver/internal/domain"
	gamerecipes "naviserver/internal/recipes"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
)

func stopCommand(p *ActiveProcess) string {
	if p.StopCommand == "" {
		return "stop"
	}
	return p.StopCommand
}
func (s *Supervisor) acquireInstance(id string) (func(), error) {
	srv, err := s.Store.GetServerByID(id)
	if err != nil {
		return nil, err
	}
	if srv == nil {
		return nil, fmt.Errorf("server not found")
	}
	releasePlugin := func() {}
	if s.Plugins != nil && srv.PluginID != "" {
		releasePlugin = s.Plugins.Acquire(srv.PluginID)
	}
	value, _ := s.instances.LoadOrStore(id, &sync.Mutex{})
	lock := value.(*sync.Mutex)
	lock.Lock()
	return func() { lock.Unlock(); releasePlugin() }, nil
}

// AcquireStopped excludes start and package changes throughout a data operation.
func (s *Supervisor) AcquireStopped(id string) (func(), error) {
	release, err := s.acquireInstance(id)
	if err != nil {
		return nil, err
	}
	srv, err := s.Store.GetServerByID(id)
	if err != nil || srv == nil || srv.Status != "STOPPED" || s.IsRunning(id) {
		release()
		return nil, fmt.Errorf("server must be STOPPED with no live process")
	}
	if err := s.ensureContainerStopped(id); err != nil {
		release()
		return nil, err
	}
	return release, nil
}

// AcquireStoppedUnderPluginLease locks only the instance. The caller must already
// hold its plugin lease; reacquiring that non-reentrant lease would deadlock.
func (s *Supervisor) AcquireStoppedUnderPluginLease(id string) (func(), error) {
	value, _ := s.instances.LoadOrStore(id, &sync.Mutex{})
	lock := value.(*sync.Mutex)
	lock.Lock()
	srv, err := s.Store.GetServerByID(id)
	if err != nil || srv == nil || srv.Status != "STOPPED" || s.IsRunning(id) {
		lock.Unlock()
		return nil, fmt.Errorf("server must be STOPPED with no live process")
	}
	if err := s.ensureContainerStopped(id); err != nil {
		lock.Unlock()
		return nil, err
	}
	return lock.Unlock, nil
}

func (s *Supervisor) Context(srv *domain.Server) sdk.ServerContext {
	directory := filepath.Join(s.ServersPath, srv.FolderName)
	if srv.FolderName == "" {
		directory = filepath.Join(s.ServersPath, srv.ID)
	}
	directory, _ = filepath.Abs(directory)
	var configuration map[string]any
	_ = json.Unmarshal(srv.Configuration, &configuration)
	var pluginConfiguration map[string]any
	if srv.PluginID != "" && s.Store != nil {
		if raw, _, err := s.Store.GetPluginConfiguration(srv.PluginID); err == nil {
			_ = json.Unmarshal(raw, &pluginConfiguration)
		}
	}
	var consent []sdk.ConsentReceipt
	_ = json.Unmarshal(srv.Consent, &consent)
	return sdk.ServerContext{Consent: consent, Endpoints: srv.Endpoints, Status: srv.Status, ServerID: srv.ID, TypeID: srv.TypeID, Directory: directory, RuntimesPath: s.RuntimesPath, Version: srv.Version, Loader: srv.Loader, JavaVersion: srv.JavaVersion, RAM: srv.RAM, CustomArgs: srv.CustomArgs, Port: srv.Port, Configuration: configuration, PluginConfiguration: pluginConfiguration}
}

type pluginExecution struct {
	Command                 *exec.Cmd
	Container               *sdk.ContainerPlan
	Endpoints               []sdk.Endpoint
	Stop                    sdk.StopPlan
	ReadyPattern            string
	ReadinessTimeoutSeconds int
}

func (s *Supervisor) pluginCommand(srv *domain.Server, directory string) (pluginExecution, error) {
	var plan sdk.ExecutionPlan
	var runPreparation func() error
	readinessTimeoutSeconds := 0
	if srv.PluginID == gamerecipes.ProviderID {
		var err error
		plan, readinessTimeoutSeconds, err = s.recipePlan(srv, directory)
		if err != nil {
			return pluginExecution{}, err
		}
	} else {
		host, err := s.Plugins.Get(srv.PluginID)
		if err != nil {
			return pluginExecution{}, err
		}
		if err = host.Call(context.Background(), "execution.plan", s.Context(srv), &plan); err != nil {
			return pluginExecution{}, err
		}
		if len(plan.Preparation) > 0 {
			runPreparation = func() error {
				for _, action := range plan.Preparation {
					var result any
					if err := host.CallOperation(context.Background(), action.Method, action.Params, &result); err != nil {
						return err
					}
				}
				return nil
			}
		}
	}
	if plan.Container != nil {
		if err := containerexec.ValidatePlan(plan); err != nil {
			return pluginExecution{}, fmt.Errorf("invalid container execution plan: %w", err)
		}
		endpoints := make([]sdk.Endpoint, 0, len(plan.Container.Endpoints))
		for _, endpoint := range plan.Container.Endpoints {
			endpoints = append(endpoints, sdk.Endpoint{Name: endpoint.Name, Protocol: endpoint.Protocol, Port: endpoint.HostPort})
		}
		if err := validateExecutionEndpoints(endpoints); err != nil {
			return pluginExecution{}, err
		}
		if srv.Endpoints != nil && !sameEndpoints(srv.Endpoints, endpoints) {
			return pluginExecution{}, fmt.Errorf("execution endpoints do not match the server's persisted allocation")
		}
		if err := s.Store.UpdateServerEndpoints(srv.ID, endpoints); err != nil {
			return pluginExecution{}, err
		}
		srv.Endpoints = endpoints
		return pluginExecution{Container: plan.Container, Endpoints: endpoints, Stop: plan.Stop, ReadyPattern: plan.ReadyPattern, ReadinessTimeoutSeconds: readinessTimeoutSeconds}, nil
	}
	if plan.Executable == "" {
		return pluginExecution{}, fmt.Errorf("execution provider returned no executable")
	}
	if err := validateExecutionEndpoints(plan.Endpoints); err != nil {
		return pluginExecution{}, err
	}
	if srv.Endpoints != nil && !sameEndpoints(srv.Endpoints, plan.Endpoints) {
		return pluginExecution{}, fmt.Errorf("execution endpoints do not match the server's persisted allocation")
	}
	if runPreparation != nil {
		if err := runPreparation(); err != nil {
			return pluginExecution{}, err
		}
	}
	srv.Endpoints = plan.Endpoints
	if err := s.Store.UpdateServerEndpoints(srv.ID, plan.Endpoints); err != nil {
		return pluginExecution{}, err
	}
	cmd := exec.Command(plan.Executable, plan.Args...)
	cmd.Dir = plan.Directory
	if cmd.Dir == "" {
		cmd.Dir = directory
	}
	cmd.Env = os.Environ()
	for key, value := range plan.Env {
		cmd.Env = append(cmd.Env, key+"="+value)
	}
	return pluginExecution{Command: cmd, Endpoints: plan.Endpoints, Stop: plan.Stop, ReadyPattern: plan.ReadyPattern, ReadinessTimeoutSeconds: readinessTimeoutSeconds}, nil
}

func validateExecutionEndpoints(endpoints []sdk.Endpoint) error {
	for i, endpoint := range endpoints {
		end := endpoint.PortEnd
		if end == 0 {
			end = endpoint.Port
		}
		if endpoint.Port < 1 || end < endpoint.Port || end > 65535 {
			return fmt.Errorf("invalid endpoint port range")
		}
		for _, prior := range endpoints[:i] {
			if sdk.EndpointsOverlap(endpoint, prior) {
				return fmt.Errorf("endpoint %s overlaps endpoint %s", endpoint.Name, prior.Name)
			}
		}
		for port := endpoint.Port; port <= end; port++ {
			address := net.JoinHostPort(endpoint.Host, strconv.Itoa(port))
			switch endpoint.Protocol {
			case "tcp":
				listener, e := net.Listen("tcp", address)
				if e != nil {
					return fmt.Errorf("endpoint %s: %w", endpoint.Name, e)
				}
				_ = listener.Close()
			case "udp":
				listener, e := net.ListenPacket("udp", address)
				if e != nil {
					return fmt.Errorf("endpoint %s: %w", endpoint.Name, e)
				}
				_ = listener.Close()
			default:
				return fmt.Errorf("unsupported endpoint protocol %q", endpoint.Protocol)
			}
		}
	}
	return nil
}

func sameEndpoints(left, right []sdk.Endpoint) bool {
	if len(left) != len(right) {
		return false
	}
	matched := make([]bool, len(right))
	for _, a := range left {
		aEnd := a.PortEnd
		if aEnd == 0 {
			aEnd = a.Port
		}
		found := false
		for i, b := range right {
			if matched[i] {
				continue
			}
			bEnd := b.PortEnd
			if bEnd == 0 {
				bEnd = b.Port
			}
			if a.Name == b.Name && a.Protocol == b.Protocol && a.Host == b.Host && a.Port == b.Port && aEnd == bEnd {
				matched[i] = true
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func (s *Supervisor) recipePlan(srv *domain.Server, directory string) (sdk.ExecutionPlan, int, error) {
	ref := gamerecipes.Ref{ID: srv.RecipeID, Version: srv.RecipeVersion, Digest: srv.RecipeDigest}
	revision, err := s.Plugins.ResolveRecipe(ref)
	if err != nil {
		return sdk.ExecutionPlan{}, 0, fmt.Errorf("resolve pinned recipe: %w", err)
	}
	if revision.Document.TypeID() != srv.TypeID {
		return sdk.ExecutionPlan{}, 0, fmt.Errorf("recipe pin does not own server type %q", srv.TypeID)
	}
	var consent []sdk.ConsentReceipt
	if err := json.Unmarshal(srv.Consent, &consent); err != nil || len(consent) == 0 {
		return sdk.ExecutionPlan{}, 0, fmt.Errorf("recipe terms consent is unavailable")
	}
	if err := gamerecipes.ValidateConsent(revision.Document.Terms, consent, consent[0].UserID); err != nil {
		return sdk.ExecutionPlan{}, 0, fmt.Errorf("recipe terms consent is invalid: %w", err)
	}
	var configuration map[string]any
	if err := json.Unmarshal(srv.Configuration, &configuration); err != nil {
		return sdk.ExecutionPlan{}, 0, fmt.Errorf("invalid recipe configuration: %w", err)
	}
	return revision.Document.BuildPlan(directory, configuration)
}

func (s *Supervisor) pluginMetrics(record *domain.Server, stats *domain.ServerStats) {
	if s.Plugins == nil || record == nil || stats == nil {
		return
	}
	pluginID := record.PluginID
	recipeProvider := record.PluginID == gamerecipes.ProviderID
	var capabilities *sdk.Capabilities
	if recipeProvider {
		ref := gamerecipes.Ref{ID: record.RecipeID, Version: record.RecipeVersion, Digest: record.RecipeDigest}
		provider, err := s.Plugins.ResolveRecipeProvider(ref)
		if err != nil || provider == nil {
			return
		}
		serverType, err := s.Plugins.ResolveType(gamerecipes.ProviderID, record.TypeID, &ref)
		if err != nil || (!serverType.Capabilities.Players && len(serverType.Capabilities.Metrics) == 0) {
			return
		}
		pluginID = provider.Record.Manifest.ID
		capabilities = &serverType.Capabilities
	}
	if recipeProvider {
		release := s.Plugins.Acquire(pluginID)
		defer release()
	}
	host, err := s.Plugins.Get(pluginID)
	if err != nil || (!recipeProvider && !host.Available()) {
		return
	}
	var metrics sdk.Metrics
	if err = host.Call(context.Background(), "metrics", s.Context(record), &metrics); err != nil {
		return
	}
	if capabilities != nil {
		if !capabilities.Players {
			metrics.Players = nil
		}
		declared := make(map[string]bool, len(capabilities.Metrics))
		metricTypes := make(map[string]string, len(capabilities.Metrics))
		for _, metric := range capabilities.Metrics {
			declared[metric.ID] = true
			metricTypes[metric.ID] = metric.Type
		}
		filtered := make(map[string]any)
		for id, value := range metrics.Additional {
			if declared[id] && validRecipeMetricValue(metricTypes[id], value) {
				filtered[id] = value
			}
		}
		metrics.Additional = filtered
	}
	stats.Additional = metrics.Additional
	stats.PlayerObservation = metrics.Players
	if metrics.Players != nil {
		stats.OnlinePlayers = metrics.Players.Online
		stats.MaxPlayers = metrics.Players.Max
		for _, player := range metrics.Players.Players {
			stats.Players = append(stats.Players, domain.Player{Name: player.Name, ID: player.ID})
		}
	}
}

func validRecipeMetricValue(kind string, value any) bool {
	switch item := value.(type) {
	case float64:
		return kind == "number" || (kind == "integer" && math.Trunc(item) == item)
	case string:
		return kind == "string"
	case bool:
		return kind == "boolean"
	default:
		return false
	}
}

// Reservations are independent of plugin identity and held for the whole game
// lifetime. Wildcard/dual-stack endpoints conservatively share one port space.
func (s *Supervisor) reserveEndpoints(id string, endpoints []sdk.Endpoint) (func(), error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.endpointReservations == nil {
		s.endpointReservations = map[string][]sdk.Endpoint{}
	}
	for other, reserved := range s.endpointReservations {
		if other == id {
			continue
		}
		for _, endpoint := range endpoints {
			for _, prior := range reserved {
				if sdk.EndpointsOverlap(endpoint, prior) {
					return nil, fmt.Errorf("endpoint %s overlaps running server %s", endpoint.Name, other)
				}
			}
		}
	}
	s.endpointReservations[id] = append([]sdk.Endpoint(nil), endpoints...)
	return func() { s.mu.Lock(); delete(s.endpointReservations, id); s.mu.Unlock() }, nil
}
