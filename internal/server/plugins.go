package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	sdk "github.com/andre-carbajal/naviserver-plugin-sdk"
	"github.com/google/uuid"
	"naviserver/internal/domain"
	"naviserver/internal/plugins"
	gamerecipes "naviserver/internal/recipes"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type ProvisionRequest struct {
	RequestID     string               `json:"requestId,omitempty"`
	OperationID   string               `json:"-"`
	ActorID       string               `json:"-"`
	Name          string               `json:"name"`
	PluginID      string               `json:"pluginId"`
	TypeID        string               `json:"typeId"`
	Version       string               `json:"version"`
	Recipe        *gamerecipes.Ref     `json:"recipe,omitempty"`
	Configuration map[string]any       `json:"configuration"`
	Consent       []sdk.ConsentReceipt `json:"consent"`
	// InternalImportPath is reserved for trusted internal import operations; the HTTP creation API rejects importPath.
	InternalImportPath string `json:"-"`
}

func (m *Manager) Provision(ctx context.Context, request ProvisionRequest) (record *domain.Server, resultErr error) {
	if len([]rune(strings.TrimSpace(request.Name))) < 3 {
		return nil, fmt.Errorf("server name must be at least 3 characters")
	}
	if m.Plugins == nil {
		return nil, fmt.Errorf("plugin platform unavailable")
	}
	if request.PluginID == gamerecipes.ProviderID {
		return m.provisionRecipe(ctx, request)
	}
	release := m.Plugins.Acquire(request.PluginID)
	defer release()
	host, err := m.Plugins.Get(request.PluginID)
	if err != nil {
		return nil, err
	}
	var serverType *sdk.ServerType
	for _, item := range host.Manifest.Types {
		if item.ID == request.TypeID {
			copy := item
			serverType = &copy
			break
		}
	}
	if serverType == nil {
		return nil, fmt.Errorf("server type not found")
	}
	config := sdk.ApplyDefaults(serverType.Configuration, request.Configuration)
	if serverType.PortAllocations == nil {
		return nil, fmt.Errorf("server type %q has no core port-allocation declaration; update the plugin before creating instances", serverType.ID)
	}
	config, endpoints, primaryPort, releasePorts, err := PortAllocatorFor(m.Store).Prepare(*serverType, config, nil, "")
	if err != nil {
		return nil, fmt.Errorf("allocate server endpoints: %w", err)
	}
	defer releasePorts()
	if err = sdk.ValidateConfiguration(serverType.Configuration, config); err != nil {
		return nil, fmt.Errorf("allocated configuration is invalid: %w", err)
	}
	configuration := config
	var cleanupPath string
	keepFiles := false
	defer func() {
		if cleanupPath != "" && !keepFiles {
			if errors.Is(resultErr, sdk.ErrCancelUnacknowledged) {
				return // The provider may still be writing; preserve the stage for manual reconciliation.
			}
			if err := os.RemoveAll(cleanupPath); err != nil {
				resultErr = errors.Join(resultErr, fmt.Errorf("failed to remove incomplete installation: %w", err))
			}
		}
	}()

	if request.Name == "" {
		return nil, fmt.Errorf("name required")
	}
	id := uuid.NewString()
	folder := sanitizeFolderName(request.Name) + "-" + id[:8]
	directory := filepath.Join(m.ServersPath, folder)
	method := "provision.install"
	if request.InternalImportPath != "" {
		imported, err := filepath.Abs(request.InternalImportPath)
		if err != nil {
			return nil, err
		}
		root, _ := filepath.Abs(m.ServersPath)
		relative, err := filepath.Rel(root, imported)
		if err != nil || filepath.Dir(relative) != "." || relative == "." {
			return nil, fmt.Errorf("import must be an existing direct folder in the managed servers directory")
		}
		records, err := m.Store.ListServers()
		if err != nil {
			return nil, err
		}
		for _, record := range records {
			if record.FolderName == relative {
				return nil, fmt.Errorf("directory already registered")
			}
		}
		resolved, err := filepath.EvalSymlinks(imported)
		if err != nil || resolved != imported {
			return nil, fmt.Errorf("import directory cannot be a symlink")
		}
		folder = relative
		directory = imported
		method = "provision.import"
	} else {
		if err = os.MkdirAll(m.ServersPath, 0755); err != nil {
			return nil, err
		}
		directory = filepath.Join(m.ServersPath, ".plugin-stage-"+id)
		if err = os.Mkdir(directory, 0700); err != nil {
			return nil, err
		}
		cleanupPath = directory
	}
	directory, err = filepath.Abs(directory)
	if err != nil {
		return nil, err
	}
	if cleanupPath != "" {
		cleanupPath = directory
	}
	pluginConfiguration := map[string]any{}
	if raw, _, readErr := m.Store.GetPluginConfiguration(request.PluginID); readErr != nil {
		return nil, readErr
	} else if err = json.Unmarshal(raw, &pluginConfiguration); err != nil {
		return nil, fmt.Errorf("invalid plugin configuration: %w", err)
	}
	serverContext := sdk.ServerContext{ServerID: id, TypeID: request.TypeID, Directory: directory, RuntimesPath: m.RuntimesPath, Version: request.Version, Port: primaryPort, Endpoints: endpoints, Configuration: configuration, PluginConfiguration: pluginConfiguration, Consent: request.Consent, OperationID: request.OperationID}
	if serverContext.OperationID == "" {
		serverContext.OperationID = uuid.NewString()
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	var result sdk.ProvisionResult
	if err = host.CallOperation(ctx, method, serverContext, &result); err != nil {
		if errors.Is(err, sdk.ErrCancelUnacknowledged) {
			return nil, err
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, err
	}
	providerConfiguration := result.Configuration
	if result.Configuration != nil {
		configuration = result.Configuration
	}
	allocationChanged := allocatedConfigurationChanged(*serverType, config, providerConfiguration)
	if err = preserveAllocatedConfiguration(*serverType, config, configuration); err != nil {
		return nil, err
	}
	if err = sdk.ValidateConfiguration(serverType.Configuration, configuration); err != nil {
		return nil, err
	}
	if method == "provision.import" && allocationChanged {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		applyContext := serverContext
		applyContext.Configuration = configuration
		var applied any
		if err = host.Call(ctx, "configuration.apply", applyContext, &applied); err != nil {
			return nil, fmt.Errorf("apply allocated endpoints to imported configuration: %w", err)
		}
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	raw, err := json.Marshal(configuration)
	if err != nil {
		return nil, err
	}
	consent, _ := json.Marshal(request.Consent)
	record = &domain.Server{Consent: consent, ID: id, Name: request.Name, FolderName: folder, PluginID: request.PluginID, TypeID: request.TypeID, Configuration: raw, Endpoints: endpoints, Version: result.Version, Status: "STOPPED", CreatedAt: time.Now(), Capabilities: &serverType.Capabilities, PluginAvailable: host.Available()}
	record.Port = primaryPort
	if cleanupPath != "" {
		target, targetErr := filepath.Abs(filepath.Join(m.ServersPath, folder))
		if targetErr != nil {
			return nil, targetErr
		}
		if _, targetErr = os.Lstat(target); targetErr == nil {
			return nil, fmt.Errorf("server directory already exists")
		} else if !os.IsNotExist(targetErr) {
			return nil, targetErr
		}
		if err = os.Rename(directory, target); err != nil {
			return nil, err
		}
		cleanupPath = target
	}
	if err = m.Store.SaveServer(record); err != nil {
		return nil, err
	}
	m.decorate(record)
	keepFiles = true
	return record, nil
}

func allocatedConfigurationChanged(typ sdk.ServerType, allocated, provider map[string]any) bool {
	if provider == nil {
		return false
	}
	for _, allocation := range typ.PortAllocations {
		if allocation.ConfigKey != "" && !sameConfigValue(allocated[allocation.ConfigKey], provider[allocation.ConfigKey]) {
			return true
		}
	}
	return false
}

func preserveAllocatedConfiguration(typ sdk.ServerType, allocated, returned map[string]any) error {
	if returned == nil {
		return nil
	}
	for _, allocation := range typ.PortAllocations {
		if allocation.ConfigKey != "" {
			returned[allocation.ConfigKey] = allocated[allocation.ConfigKey]
		}
		if allocation.CountConfigKey != "" && !sameConfigValue(allocated[allocation.CountConfigKey], returned[allocation.CountConfigKey]) {
			return fmt.Errorf("provider changed core-owned port allocation count %q", allocation.CountConfigKey)
		}
		if allocation.HostConfigKey != "" && !sameConfigValue(allocated[allocation.HostConfigKey], returned[allocation.HostConfigKey]) {
			return fmt.Errorf("provider changed core-owned endpoint host %q", allocation.HostConfigKey)
		}
		for key := range allocation.When {
			if !sameConfigValue(allocated[key], returned[key]) {
				return fmt.Errorf("provider changed endpoint allocation selector %q", key)
			}
		}
	}
	return nil
}

func (m *Manager) decorate(record *domain.Server) {
	if m.Plugins == nil || record.PluginID == "" {
		return
	}
	if record.PluginID == gamerecipes.ProviderID {
		ref := gamerecipes.Ref{ID: record.RecipeID, Version: record.RecipeVersion, Digest: record.RecipeDigest}
		serverType, err := m.Plugins.ResolveType(record.PluginID, record.TypeID, &ref)
		if err == nil {
			record.PluginAvailable = true
			capabilities := serverType.Capabilities
			record.Capabilities = &capabilities
		}
		if provider, providerErr := m.Plugins.ResolveRecipeProvider(ref); providerErr == nil && provider != nil {
			record.ProviderID = provider.Record.Manifest.ID
		}
		return
	}
	host, err := m.Plugins.Get(record.PluginID)
	if err != nil {
		return
	}
	for _, item := range host.Manifest.Types {
		if item.ID == record.TypeID {
			copy := item.Capabilities
			record.Capabilities = &copy
		}
	}
	m.resolvePluginCapabilities(record, host)
	record.PluginAvailable = host.Available()
}

func (m *Manager) resolvePluginCapabilities(record *domain.Server, host *plugins.Host) {
	if record == nil || host == nil || record.Capabilities == nil {
		return
	}
	if !host.Available() {
		if host.Directory == "" || host.Manifest.EntryPoint == "" {
			return
		}
		if _, err := os.Stat(filepath.Join(host.Directory, host.Manifest.EntryPoint)); err != nil {
			return
		}
	}
	cacheKey := fmt.Sprintf("%s\x00%s\x00%s\x00%s", host.Manifest.ID, host.Manifest.Version, record.TypeID, string(record.Configuration))
	m.capabilityCacheMu.Lock()
	if m.capabilityCache != nil {
		if entry, ok := m.capabilityCache[cacheKey]; ok {
			m.capabilityCacheMu.Unlock()
			if entry.capabilities != nil {
				resolved := *entry.capabilities
				record.Capabilities = &resolved
			}
			return
		}
	}
	m.capabilityCacheMu.Unlock()

	var serverCtx sdk.ServerContext
	if m.PluginContext != nil {
		serverCtx = m.PluginContext(record)
	} else {
		var conf map[string]any
		if len(record.Configuration) > 0 {
			_ = json.Unmarshal(record.Configuration, &conf)
		}
		serverCtx = sdk.ServerContext{
			ServerID:      record.ID,
			TypeID:        record.TypeID,
			Version:       record.Version,
			Port:          record.Port,
			Status:        record.Status,
			Configuration: conf,
		}
	}

	callCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	var resp struct {
		Capabilities *sdk.Capabilities `json:"capabilities"`
	}
	err := host.Call(callCtx, "server.capabilities", serverCtx, &resp)
	if err == nil && resp.Capabilities != nil {
		resolved := *resp.Capabilities
		record.Capabilities = &resolved
		copied := resolved
		m.storeCachedCapabilities(cacheKey, &copied)
		return
	}
	if host.Available() {
		m.storeCachedCapabilities(cacheKey, nil)
	}
}

func (m *Manager) storeCachedCapabilities(key string, caps *sdk.Capabilities) {
	m.capabilityCacheMu.Lock()
	defer m.capabilityCacheMu.Unlock()
	if m.capabilityCache == nil {
		m.capabilityCache = map[string]cachedServerCapabilities{}
	}
	m.capabilityCache[key] = cachedServerCapabilities{capabilities: caps}
}

func configInt(configuration map[string]any, key string) int {
	switch value := configuration[key].(type) {
	case int:
		return value
	case float64:
		return int(value)
	}
	return 0
}
