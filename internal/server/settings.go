package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	sdk "github.com/andre-carbajal/naviserver-plugin-sdk"
	"naviserver/internal/domain"
	gamerecipes "naviserver/internal/recipes"
)

func (m *Manager) GetServerSettings(id string) (map[string]any, error) {
	srv, err := m.GetServer(id)
	if err != nil {
		return nil, err
	}
	if srv == nil {
		return nil, fmt.Errorf("server not found")
	}
	if m.Plugins == nil || srv.PluginID == "" {
		return nil, fmt.Errorf("server plugin is not configured")
	}
	host, err := m.Plugins.Get(srv.PluginID)
	if err != nil {
		return nil, err
	}
	if m.PluginContext == nil {
		return nil, fmt.Errorf("plugin server context is unavailable")
	}
	input := m.PluginContext(srv)
	if input.Configuration == nil {
		input.Configuration = map[string]any{}
	}
	input.Configuration["name"] = srv.Name
	var result map[string]any
	if err = host.Call(context.Background(), "settings.get", input, &result); err != nil {
		return nil, err
	}
	return result, nil
}

func (m *Manager) UpdateServerSettings(id string, next map[string]any) error {
	srv, err := m.GetServer(id)
	if err != nil {
		return err
	}
	if srv == nil {
		return fmt.Errorf("server not found")
	}
	if srv.Status != "STOPPED" {
		return fmt.Errorf("server must be stopped to update settings")
	}
	if m.Plugins == nil || srv.PluginID == "" {
		return fmt.Errorf("server plugin is not configured")
	}
	if m.PluginContext == nil {
		return fmt.Errorf("plugin server context is unavailable")
	}

	if m.AcquireStopped != nil {
		release, err := m.AcquireStopped(id)
		if err != nil {
			return err
		}
		defer release()
	}

	name := srv.Name
	if rawName, ok := next["name"].(string); ok {
		trimmed := strings.TrimSpace(rawName)
		if len([]rune(trimmed)) < 3 || len([]rune(trimmed)) > 100 {
			return fmt.Errorf("name must be between 3 and 100 characters")
		}
		name = trimmed
	}

	var rename *serverFolderRename
	if name != srv.Name {
		rename, err = m.prepareServerFolderRename(srv, name)
		if err != nil {
			return err
		}
	}
	var folderName *string
	if rename != nil {
		folderName = &rename.folderName
	}

	host, err := m.Plugins.Get(srv.PluginID)
	if err != nil {
		return err
	}

	configuration := map[string]any{}
	if len(srv.Configuration) > 0 {
		if err := json.Unmarshal(srv.Configuration, &configuration); err != nil {
			return err
		}
	}
	if configuration == nil {
		configuration = map[string]any{}
	}
	delete(configuration, "name")
	// Sync any schema-declared configuration keys supplied in next back into Configuration.
	for _, st := range host.Manifest.Types {
		if st.ID == srv.TypeID {
			for key := range st.Configuration.Properties {
				if val, exists := next[key]; exists {
					configuration[key] = val
				}
			}
			break
		}
	}
	rawConfiguration, err := json.Marshal(configuration)
	if err != nil {
		return err
	}

	var rollback func() error
	pluginServer := *srv
	pluginServer.Name = name
	if rename != nil {
		rollback, err = applyServerFolderRename(rename)
		if err != nil {
			return fmt.Errorf("failed to rename server folder: %w", err)
		}
		pluginServer.FolderName = rename.folderName
	}
	rollbackFolder := func(cause error) error {
		if rollback == nil {
			return cause
		}
		if rollbackErr := rollback(); rollbackErr != nil {
			return fmt.Errorf("%w (failed to restore server folder: %v)", cause, rollbackErr)
		}
		return cause
	}

	rawContext, err := json.Marshal(m.PluginContext(&pluginServer))
	if err != nil {
		return rollbackFolder(err)
	}
	var input map[string]any
	if err = json.Unmarshal(rawContext, &input); err != nil {
		return rollbackFolder(err)
	}
	input["request"] = next
	var result any
	if err = host.Call(context.Background(), "settings.apply", input, &result); err != nil {
		return rollbackFolder(err)
	}

	if err = m.Store.UpdatePluginSettings(id, name, folderName, rawConfiguration); err != nil {
		return rollbackFolder(err)
	}
	return nil
}

func (m *Manager) GetVersionOptions(id string) ([]string, error) {
	srv, err := m.GetServer(id)
	if err != nil {
		return nil, err
	}
	if srv == nil {
		return nil, fmt.Errorf("server not found")
	}
	if srv.PluginID == gamerecipes.ProviderID {
		return nil, fmt.Errorf("recipe version options are not supported")
	}
	if m.Plugins == nil || srv.PluginID == "" {
		return nil, fmt.Errorf("server plugin is not configured")
	}

	host, err := m.Plugins.Get(srv.PluginID)
	if err != nil {
		return nil, err
	}

	params := map[string]any{}
	if len(srv.Configuration) > 0 {
		var conf map[string]any
		if json.Unmarshal(srv.Configuration, &conf) == nil {
			for k, v := range conf {
				params[k] = v
			}
		}
	}

	var out struct {
		Versions []string `json:"versions"`
		Metadata *struct {
			MinecraftVersions []string `json:"minecraftVersions"`
		} `json:"metadata"`
	}
	if err := host.Call(context.Background(), "create.options", map[string]any{
		"typeId": srv.TypeID,
		"params": params,
	}, &out); err == nil {
		if len(out.Versions) > 0 {
			return out.Versions, nil
		}
		if out.Metadata != nil && len(out.Metadata.MinecraftVersions) > 0 {
			return out.Metadata.MinecraftVersions, nil
		}
	}

	if m.PluginContext != nil {
		var versions []string
		if err := host.Call(context.Background(), "provider.versions", m.PluginContext(srv), &versions); err == nil {
			return versions, nil
		}
	}

	return nil, fmt.Errorf("plugin %s did not return available version options", srv.PluginID)
}

func (m *Manager) ValidateServerVersionUpdate(id, targetVersion string) (*domain.Server, string, error) {
	srv, err := m.GetServer(id)
	if err != nil {
		return nil, "", err
	}
	if srv == nil {
		return nil, "", fmt.Errorf("server not found")
	}
	if srv.PluginID == gamerecipes.ProviderID {
		return nil, "", fmt.Errorf("recipe version update is not supported; the instance pin is immutable")
	}
	if srv.Status != "STOPPED" {
		return nil, "", fmt.Errorf("server must be stopped to update version")
	}

	version := strings.TrimSpace(targetVersion)
	if version == "" {
		return nil, "", fmt.Errorf("version is required")
	}
	isFuture, comparable := isFutureVersion(version, srv.Version)
	if !comparable {
		return nil, "", fmt.Errorf("unable to compare versions: current=%s target=%s", srv.Version, version)
	}
	if !isFuture {
		return nil, "", fmt.Errorf("target version must be greater than current version")
	}

	versions, err := m.GetVersionOptions(id)
	if err != nil {
		return nil, "", err
	}

	if !slices.Contains(versions, version) {
		return nil, "", fmt.Errorf("version %s is not available for server type %s", version, srv.TypeID)
	}

	return srv, version, nil
}

func (m *Manager) ApplyServerVersionUpdate(id, version string) (string, error) {
	return m.ApplyServerVersionUpdateContext(context.Background(), id, version, "")
}

func (m *Manager) ApplyServerVersionUpdateContext(ctx context.Context, id, version, operationID string) (string, error) {
	srv, err := m.GetServer(id)
	if err != nil {
		return "", err
	}
	if srv == nil {
		return "", fmt.Errorf("server not found")
	}
	if srv.PluginID == gamerecipes.ProviderID {
		return "", fmt.Errorf("recipe version update is not supported; the instance pin is immutable")
	}
	if m.Plugins == nil || srv.PluginID == "" {
		return "", fmt.Errorf("server plugin is not configured")
	}
	if m.PluginContext == nil {
		return "", fmt.Errorf("plugin server context is unavailable")
	}

	if m.AcquireStopped != nil {
		release, err := m.AcquireStopped(id)
		if err != nil {
			return "", err
		}
		defer release()
	}
	host, err := m.Plugins.Get(srv.PluginID)
	if err != nil {
		return "", err
	}
	input := m.PluginContext(srv)
	input.Version = version
	input.OperationID = operationID
	if input.Configuration == nil {
		input.Configuration = map[string]any{}
	}
	_, hasConfigVersion := input.Configuration["version"]
	hasSchemaVersion := false
	for _, serverType := range host.Manifest.Types {
		if serverType.ID == srv.TypeID {
			_, hasSchemaVersion = serverType.Configuration.Properties["version"]
			break
		}
	}
	if hasConfigVersion || hasSchemaVersion {
		input.Configuration["version"] = version
	}
	var result sdk.ProvisionResult
	if err = host.CallOperation(ctx, "provision.update", input, &result); err != nil {
		if errors.Is(err, sdk.ErrCancelUnacknowledged) || errors.Is(err, sdk.ErrDisconnected) {
			return "", err
		}
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", err
	}
	if result.Version == "" {
		result.Version = version
	}
	if err = m.Store.UpdateServerVersion(id, result.Version); err != nil {
		return "", err
	}
	if hasConfigVersion || hasSchemaVersion {
		raw, _ := json.Marshal(input.Configuration)
		if err = m.Store.UpdatePluginConfiguration(id, raw); err != nil {
			return "", err
		}
	}
	return result.Version, nil
}

func isFutureVersion(candidate, current string) (bool, bool) {
	candParts, okCand := parseNumericVersion(candidate)
	currParts, okCurr := parseNumericVersion(current)
	if !okCand || !okCurr {
		return false, false
	}

	maxLen := max(len(candParts), len(currParts))
	for i := range maxLen {
		var cVal, curVal int
		if i < len(candParts) {
			cVal = candParts[i]
		}
		if i < len(currParts) {
			curVal = currParts[i]
		}
		if cVal != curVal {
			return cVal > curVal, true
		}
	}
	return false, true
}

func parseNumericVersion(v string) ([]int, bool) {
	trimmed := strings.TrimSpace(v)
	if trimmed == "" {
		return nil, false
	}
	trimmed = strings.TrimPrefix(trimmed, "v")
	if idx := strings.IndexAny(trimmed, "-+"); idx >= 0 {
		trimmed = trimmed[:idx]
	}
	segments := strings.Split(trimmed, ".")
	if len(segments) == 0 {
		return nil, false
	}
	parts := make([]int, 0, len(segments))
	for _, seg := range segments {
		if seg == "" {
			return nil, false
		}
		num, err := strconv.Atoi(seg)
		if err != nil || num < 0 {
			return nil, false
		}
		parts = append(parts, num)
	}
	return parts, true
}
