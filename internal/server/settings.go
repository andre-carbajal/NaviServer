package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	sdk "github.com/andre-carbajal/naviserver-plugin-sdk"
	"naviserver/internal/domain"
	gamerecipes "naviserver/internal/recipes"
	"naviserver/internal/version"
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

type VersionOptionsDetails struct {
	Versions                []string `json:"versions"`
	Loader                  string   `json:"loader,omitempty"`
	CurrentVersion          string   `json:"currentVersion,omitempty"`
	CurrentLoaderVersion    string   `json:"currentLoaderVersion,omitempty"`
	CurrentBuildVersion     string   `json:"currentBuildVersion,omitempty"`
	CurrentInstallerVersion string   `json:"currentInstallerVersion,omitempty"`
	LoaderVersions          []string `json:"loaderVersions,omitempty"`
	BuildVersions           []string `json:"buildVersions,omitempty"`
	InstallerVersions       []string `json:"installerVersions,omitempty"`
}

type VersionUpdateTarget struct {
	Version          string `json:"version"`
	LoaderVersion    string `json:"loaderVersion,omitempty"`
	BuildVersion     string `json:"buildVersion,omitempty"`
	InstallerVersion string `json:"installerVersion,omitempty"`
}

func (m *Manager) GetVersionOptions(id string) ([]string, error) {
	details, err := m.GetVersionOptionsFor(id, "")
	if err != nil {
		return nil, err
	}
	return details.Versions, nil
}

func (m *Manager) GetVersionOptionsFor(id, selectedVersion string) (VersionOptionsDetails, error) {
	srv, err := m.GetServer(id)
	if err != nil {
		return VersionOptionsDetails{}, err
	}
	if srv == nil {
		return VersionOptionsDetails{}, fmt.Errorf("server not found")
	}
	if srv.PluginID == gamerecipes.ProviderID {
		return VersionOptionsDetails{}, fmt.Errorf("recipe version options are not supported")
	}
	if m.Plugins == nil || srv.PluginID == "" {
		return VersionOptionsDetails{}, fmt.Errorf("server plugin is not configured")
	}

	host, err := m.Plugins.Get(srv.PluginID)
	if err != nil {
		return VersionOptionsDetails{}, err
	}

	params := map[string]any{}
	conf := map[string]any{}
	if len(srv.Configuration) > 0 {
		if json.Unmarshal(srv.Configuration, &conf) == nil {
			for k, v := range conf {
				params[k] = v
			}
		}
	}
	if target := strings.TrimSpace(selectedVersion); target != "" {
		params["version"] = target
	} else if srv.Version != "" {
		params["version"] = srv.Version
	}

	details := VersionOptionsDetails{
		CurrentVersion: srv.Version,
	}
	if v, ok := conf["loader"].(string); ok {
		details.Loader = v
	}
	if v, ok := conf["loaderVersion"].(string); ok {
		details.CurrentLoaderVersion = v
	}
	if v, ok := conf["buildVersion"].(string); ok {
		details.CurrentBuildVersion = v
	}
	if v, ok := conf["installerVersion"].(string); ok {
		details.CurrentInstallerVersion = v
	}

	var out struct {
		Versions []string `json:"versions"`
		Metadata *struct {
			MinecraftVersions []string `json:"minecraftVersions"`
			LoaderVersions    []string `json:"loaderVersions"`
			BuildVersions     []string `json:"buildVersions"`
			InstallerVersions []string `json:"installerVersions"`
		} `json:"metadata"`
	}
	if err := host.Call(context.Background(), "create.options", map[string]any{
		"typeId": srv.TypeID,
		"params": params,
	}, &out); err == nil {
		if len(out.Versions) > 0 {
			details.Versions = out.Versions
			return details, nil
		}
		if out.Metadata != nil {
			details.Versions = out.Metadata.MinecraftVersions
			details.LoaderVersions = out.Metadata.LoaderVersions
			details.BuildVersions = out.Metadata.BuildVersions
			details.InstallerVersions = out.Metadata.InstallerVersions
			if len(details.Versions) > 0 || len(details.LoaderVersions) > 0 || len(details.BuildVersions) > 0 {
				return details, nil
			}
		}
	}

	if m.PluginContext != nil {
		var versions []string
		if err := host.Call(context.Background(), "provider.versions", m.PluginContext(srv), &versions); err == nil {
			details.Versions = versions
			return details, nil
		}
	}

	return VersionOptionsDetails{}, fmt.Errorf("plugin %s did not return available version options", srv.PluginID)
}

func (m *Manager) ValidateServerVersionUpdate(id, targetVersion string) (*domain.Server, string, error) {
	srv, validated, err := m.ValidateServerVersionTarget(id, VersionUpdateTarget{Version: targetVersion})
	if err != nil {
		return nil, "", err
	}
	return srv, validated.Version, nil
}

func (m *Manager) ValidateServerVersionTarget(id string, target VersionUpdateTarget) (*domain.Server, VersionUpdateTarget, error) {
	srv, err := m.GetServer(id)
	if err != nil {
		return nil, VersionUpdateTarget{}, err
	}
	if srv == nil {
		return nil, VersionUpdateTarget{}, fmt.Errorf("server not found")
	}
	if srv.PluginID == gamerecipes.ProviderID {
		return nil, VersionUpdateTarget{}, fmt.Errorf("recipe version update is not supported; the instance pin is immutable")
	}
	if srv.Status != "STOPPED" {
		return nil, VersionUpdateTarget{}, fmt.Errorf("server must be stopped to update version")
	}

	target.Version = strings.TrimSpace(target.Version)
	target.LoaderVersion = strings.TrimSpace(target.LoaderVersion)
	target.BuildVersion = strings.TrimSpace(target.BuildVersion)
	target.InstallerVersion = strings.TrimSpace(target.InstallerVersion)
	if target.Version == "" {
		return nil, VersionUpdateTarget{}, fmt.Errorf("version is required")
	}

	opts, err := m.GetVersionOptionsFor(id, target.Version)
	if err != nil {
		return nil, VersionUpdateTarget{}, err
	}

	sameMC := target.Version == srv.Version
	loaderChanged := (target.LoaderVersion != "" && target.LoaderVersion != opts.CurrentLoaderVersion) ||
		(target.BuildVersion != "" && target.BuildVersion != opts.CurrentBuildVersion) ||
		(target.InstallerVersion != "" && target.InstallerVersion != opts.CurrentInstallerVersion)

	if sameMC {
		if !loaderChanged {
			return nil, VersionUpdateTarget{}, fmt.Errorf("target version must be greater than current version")
		}
		if target.LoaderVersion != "" && target.LoaderVersion != opts.CurrentLoaderVersion &&
			opts.CurrentLoaderVersion != "" && !isHigherSubVersion(target.LoaderVersion, opts.CurrentLoaderVersion, opts.LoaderVersions) {
			return nil, VersionUpdateTarget{}, fmt.Errorf("target loader version must be greater than current version")
		}
		if target.BuildVersion != "" && target.BuildVersion != opts.CurrentBuildVersion &&
			opts.CurrentBuildVersion != "" && !isHigherSubVersion(target.BuildVersion, opts.CurrentBuildVersion, opts.BuildVersions) {
			return nil, VersionUpdateTarget{}, fmt.Errorf("target build version must be greater than current version")
		}
		if target.InstallerVersion != "" && target.InstallerVersion != opts.CurrentInstallerVersion &&
			opts.CurrentInstallerVersion != "" && !isHigherSubVersion(target.InstallerVersion, opts.CurrentInstallerVersion, opts.InstallerVersions) {
			return nil, VersionUpdateTarget{}, fmt.Errorf("target installer version must be greater than current version")
		}
	} else {
		isFuture, isComparable := isFutureVersion(target.Version, srv.Version)
		if !isComparable {
			return nil, VersionUpdateTarget{}, fmt.Errorf("unable to compare versions: current=%s target=%s", srv.Version, target.Version)
		}
		if !isFuture {
			return nil, VersionUpdateTarget{}, fmt.Errorf("target version must be greater than current version")
		}
	}

	if !slices.Contains(opts.Versions, target.Version) {
		return nil, VersionUpdateTarget{}, fmt.Errorf("version %s is not available for server type %s", target.Version, srv.TypeID)
	}
	if target.LoaderVersion != "" && len(opts.LoaderVersions) > 0 && !slices.Contains(opts.LoaderVersions, target.LoaderVersion) {
		return nil, VersionUpdateTarget{}, fmt.Errorf("loader version %s is not available for %s", target.LoaderVersion, target.Version)
	}
	if target.BuildVersion != "" && len(opts.BuildVersions) > 0 && !slices.Contains(opts.BuildVersions, target.BuildVersion) {
		return nil, VersionUpdateTarget{}, fmt.Errorf("build version %s is not available for %s", target.BuildVersion, target.Version)
	}
	if target.InstallerVersion != "" && len(opts.InstallerVersions) > 0 && !slices.Contains(opts.InstallerVersions, target.InstallerVersion) {
		return nil, VersionUpdateTarget{}, fmt.Errorf("installer version %s is not available for %s", target.InstallerVersion, target.Version)
	}

	return srv, target, nil
}

func (m *Manager) ApplyServerVersionUpdate(id, version string) (string, error) {
	return m.ApplyServerVersionUpdateContext(context.Background(), id, version, "")
}

func (m *Manager) ApplyServerVersionUpdateContext(ctx context.Context, id, version, operationID string) (string, error) {
	return m.ApplyServerVersionUpdateTarget(ctx, id, VersionUpdateTarget{Version: version}, operationID)
}

func (m *Manager) ApplyServerVersionUpdateTarget(ctx context.Context, id string, target VersionUpdateTarget, operationID string) (string, error) {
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
	input.Version = target.Version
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
		input.Configuration["version"] = target.Version
	}
	if target.LoaderVersion != "" {
		input.Configuration["loaderVersion"] = target.LoaderVersion
	}
	if target.BuildVersion != "" {
		input.Configuration["buildVersion"] = target.BuildVersion
	}
	if target.InstallerVersion != "" {
		input.Configuration["installerVersion"] = target.InstallerVersion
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
		result.Version = target.Version
	}
	if err = m.Store.UpdateServerVersion(id, result.Version); err != nil {
		return "", err
	}
	if hasConfigVersion || hasSchemaVersion || target.LoaderVersion != "" || target.BuildVersion != "" || target.InstallerVersion != "" {
		raw, _ := json.Marshal(input.Configuration)
		if err = m.Store.UpdatePluginConfiguration(id, raw); err != nil {
			return "", err
		}
	}
	return result.Version, nil
}

func isFutureVersion(candidate, current string) (bool, bool) {
	cmp, ok := version.CompareNumeric(candidate, current)
	if !ok {
		return false, false
	}
	return cmp > 0, true
}

func isHigherSubVersion(candidate, current string, orderedCatalog []string) bool {
	cNorm := strings.TrimSpace(strings.TrimPrefix(candidate, "v"))
	curNorm := strings.TrimSpace(strings.TrimPrefix(current, "v"))
	if cNorm == "" || curNorm == "" || strings.EqualFold(cNorm, curNorm) {
		return false
	}

	cMain, cPre, _ := strings.Cut(cNorm, "-")
	curMain, curPre, _ := strings.Cut(curNorm, "-")
	cSegs, cOK := parseSubSegments(cMain)
	curSegs, curOK := parseSubSegments(curMain)
	if cOK && curOK {
		if cmp := version.CompareSegmentSlices(cSegs, curSegs); cmp != 0 {
			return cmp > 0
		}
		if cPre == "" && curPre != "" {
			return true
		}
		if cPre != "" && curPre == "" {
			return false
		}
		if cPre != curPre {
			return strings.Compare(cPre, curPre) > 0
		}
		return false
	}

	cIdx := slices.Index(orderedCatalog, candidate)
	curIdx := slices.Index(orderedCatalog, current)
	if cIdx >= 0 && curIdx >= 0 {
		return cIdx < curIdx
	}
	return false
}

func parseSubSegments(raw string) ([]string, bool) {
	normalized := strings.ReplaceAll(strings.TrimSpace(raw), "-", ".")
	if normalized == "" {
		return nil, false
	}
	return version.ParseNumericParts(normalized)
}
