package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	sdk "github.com/andre-carbajal/NaviServer/plugin-sdk"
	"github.com/google/uuid"
	"naviserver/internal/domain"
	gamerecipes "naviserver/internal/recipes"
	"os"
	"path/filepath"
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
	ImportPath    string               `json:"importPath"`
}

func (m *Manager) Provision(ctx context.Context, request ProvisionRequest) (record *domain.Server, resultErr error) {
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
	if err = sdk.ValidateConfiguration(serverType.Configuration, config); err != nil {
		return nil, err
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
	if request.ImportPath != "" {
		imported, err := filepath.Abs(request.ImportPath)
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
	serverContext := sdk.ServerContext{ServerID: id, TypeID: request.TypeID, Directory: directory, RuntimesPath: m.RuntimesPath, Version: request.Version, Configuration: configuration, Consent: request.Consent, OperationID: request.OperationID}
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
	if result.Configuration != nil {
		configuration = result.Configuration
	}
	if err = sdk.ValidateConfiguration(serverType.Configuration, configuration); err != nil {
		return nil, err
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	raw, err := json.Marshal(configuration)
	if err != nil {
		return nil, err
	}
	consent, _ := json.Marshal(request.Consent)
	record = &domain.Server{Consent: consent, ID: id, Name: request.Name, FolderName: folder, PluginID: request.PluginID, TypeID: request.TypeID, Configuration: raw, Version: result.Version, Status: "STOPPED", CreatedAt: time.Now(), Capabilities: &serverType.Capabilities, PluginAvailable: host.Available()}
	record.Port = configInt(configuration, "port")
	record.RAM = configInt(configuration, "ram")
	if value, ok := configuration["loader"].(string); ok {
		record.Loader = value
	}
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
	keepFiles = true
	return record, nil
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
	record.PluginAvailable = host.Available()
	for _, item := range host.Manifest.Types {
		if item.ID == record.TypeID {
			copy := item.Capabilities
			record.Capabilities = &copy
		}
	}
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
