package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	sdk "github.com/andre-carbajal/naviserver-plugin-sdk"
	"naviserver/internal/domain"
	"naviserver/internal/jvm"
	"naviserver/internal/loader"
	gamerecipes "naviserver/internal/recipes"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

var validGameModes = map[string]bool{
	"survival":  true,
	"creative":  true,
	"adventure": true,
	"spectator": true,
}

var validDifficulties = map[string]bool{
	"peaceful": true,
	"easy":     true,
	"normal":   true,
	"hard":     true,
}

type ServerSettings struct {
	Name                string `json:"name"`
	RAM                 int    `json:"ram"`
	CustomArgs          string `json:"customArgs"`
	Loader              string `json:"loader"`
	Version             string `json:"version"`
	JavaVersion         int    `json:"javaVersion"`
	RequiredJavaVersion int    `json:"requiredJavaVersion"`
	Gamemode            string `json:"gamemode"`
	Difficulty          string `json:"difficulty"`
	MOTD                string `json:"motd"`
	OnlineMode          bool   `json:"onlineMode"`
	SpawnProtection     int    `json:"spawnProtection"`
	PvP                 bool   `json:"pvp"`
	AllowFlight         bool   `json:"allowFlight"`
	EnableCommandBlock  bool   `json:"enableCommandBlock"`
	Hardcore            bool   `json:"hardcore"`
	WhiteList           bool   `json:"whiteList"`
	EnforceWhitelist    bool   `json:"enforceWhitelist"`
	MaxPlayers          int    `json:"maxPlayers"`
	ViewDistance        int    `json:"viewDistance"`
	SimulationDistance  int    `json:"simulationDistance"`
}

func (m *Manager) serverRootByID(id string) (string, error) {
	srv, err := m.GetServer(id)
	if err != nil {
		return "", err
	}
	if srv == nil {
		return "", fmt.Errorf("server not found")
	}

	return m.serverDirectory(srv)
}

func (m *Manager) GetServerSettings(id string) (*ServerSettings, error) {
	srv, err := m.GetServer(id)
	if err != nil {
		return nil, err
	}
	if srv == nil {
		return nil, fmt.Errorf("server not found")
	}

	if m.Plugins != nil && srv.PluginID != "" {
		host, err := m.Plugins.Get(srv.PluginID)
		if err != nil {
			return nil, err
		}
		input := m.PluginContext(srv)
		if input.Configuration == nil {
			input.Configuration = map[string]any{}
		}
		input.Configuration["name"] = srv.Name
		var result ServerSettings
		if err = host.Call(context.Background(), "settings.get", input, &result); err != nil {
			return nil, err
		}
		return &result, nil
	}

	root, err := m.serverRootByID(id)
	if err != nil {
		return nil, err
	}

	props, err := parsePropertiesFile(filepath.Join(root, "server.properties"))
	if err != nil {
		return nil, fmt.Errorf("failed to parse server.properties: %w", err)
	}

	settings := &ServerSettings{
		Name:                srv.Name,
		RAM:                 srv.RAM,
		CustomArgs:          srv.CustomArgs,
		Loader:              srv.Loader,
		Version:             srv.Version,
		JavaVersion:         srv.JavaVersion,
		RequiredJavaVersion: jvm.GetJavaVersionForMC(srv.Version),
		Gamemode:            "survival",
		Difficulty:          "easy",
		MOTD:                "A Minecraft Server",
		OnlineMode:          true,
		SpawnProtection:     16,
		PvP:                 true,
		AllowFlight:         false,
		EnableCommandBlock:  false,
		Hardcore:            false,
		MaxPlayers:          20,
		ViewDistance:        10,
		SimulationDistance:  10,
	}

	if val, ok := props.Get("gamemode"); ok && val != "" {
		settings.Gamemode = strings.ToLower(val)
	}
	if val, ok := props.Get("difficulty"); ok && val != "" {
		settings.Difficulty = strings.ToLower(val)
	}
	if val, ok := props.Get("motd"); ok {
		settings.MOTD = val
	}
	if val, ok := props.Get("online-mode"); ok {
		settings.OnlineMode = parseBoolOrDefault(val, settings.OnlineMode)
	}
	if val, ok := props.Get("spawn-protection"); ok {
		settings.SpawnProtection = parseIntOrDefault(val, settings.SpawnProtection)
	}
	if val, ok := props.Get("pvp"); ok {
		settings.PvP = parseBoolOrDefault(val, settings.PvP)
	}
	if val, ok := props.Get("allow-flight"); ok {
		settings.AllowFlight = parseBoolOrDefault(val, settings.AllowFlight)
	}
	if val, ok := props.Get("enable-command-block"); ok {
		settings.EnableCommandBlock = parseBoolOrDefault(
			val,
			settings.EnableCommandBlock,
		)
	}
	if val, ok := props.Get("hardcore"); ok {
		settings.Hardcore = parseBoolOrDefault(val, settings.Hardcore)
	}
	if val, ok := props.Get("white-list"); ok {
		settings.WhiteList = parseBoolOrDefault(val, settings.WhiteList)
	}
	if val, ok := props.Get("enforce-whitelist"); ok {
		settings.EnforceWhitelist = parseBoolOrDefault(val, settings.EnforceWhitelist)
	}
	if val, ok := props.Get("max-players"); ok {
		settings.MaxPlayers = parseIntOrDefault(val, settings.MaxPlayers)
	}
	if val, ok := props.Get("view-distance"); ok {
		settings.ViewDistance = parseIntOrDefault(val, settings.ViewDistance)
	}
	if val, ok := props.Get("simulation-distance"); ok {
		settings.SimulationDistance = parseIntOrDefault(
			val,
			settings.SimulationDistance,
		)
	}

	return settings, nil
}

func (m *Manager) UpdateServerSettings(id string, next ServerSettings) error {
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
	if err := validateSettings(next); err != nil {
		return err
	}

	var release func()
	if m.Plugins != nil && srv.PluginID != "" {
		release, err = m.AcquireStopped(id)
		if err != nil {
			return err
		}
		defer release()
	}

	name := strings.TrimSpace(next.Name)
	customArgs := strings.TrimSpace(next.CustomArgs)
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

	if m.Plugins != nil && srv.PluginID != "" {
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
		configuration["ram"] = next.RAM
		configuration["javaVersion"] = next.JavaVersion
		configuration["customArgs"] = customArgs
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
		if err = m.Store.UpdatePluginSettings(id, name, next.RAM, customArgs, next.JavaVersion, folderName, rawConfiguration); err != nil {
			return rollbackFolder(err)
		}
		return nil
	}

	root, err := m.serverDirectory(srv)
	if err != nil {
		return err
	}
	path := filepath.Join(root, "server.properties")
	props, err := parsePropertiesFile(path)
	if err != nil {
		return fmt.Errorf("failed to parse server.properties: %w", err)
	}
	props.SetMany(map[string]string{
		"gamemode":             strings.ToLower(next.Gamemode),
		"difficulty":           strings.ToLower(next.Difficulty),
		"motd":                 next.MOTD,
		"online-mode":          formatBool(next.OnlineMode),
		"spawn-protection":     strconv.Itoa(next.SpawnProtection),
		"pvp":                  formatBool(next.PvP),
		"allow-flight":         formatBool(next.AllowFlight),
		"enable-command-block": formatBool(next.EnableCommandBlock),
		"hardcore":             formatBool(next.Hardcore),
		"white-list":           formatBool(next.WhiteList),
		"enforce-whitelist":    formatBool(next.EnforceWhitelist),
		"max-players":          strconv.Itoa(next.MaxPlayers),
		"view-distance":        strconv.Itoa(next.ViewDistance),
		"simulation-distance":  strconv.Itoa(next.SimulationDistance),
	})

	var rollback func() error
	if rename != nil {
		rollback, err = applyServerFolderRename(rename)
		if err != nil {
			return fmt.Errorf("failed to rename server folder: %w", err)
		}
		path = filepath.Join(rename.to, "server.properties")
	}
	if err := props.Write(path); err != nil {
		if rollback != nil {
			if rollbackErr := rollback(); rollbackErr != nil {
				return fmt.Errorf("failed to write server.properties: %w (failed to restore server folder: %v)", err, rollbackErr)
			}
		}
		return fmt.Errorf("failed to write server.properties: %w", err)
	}
	if err = m.Store.UpdateServer(id, &name, &next.RAM, &customArgs, &next.JavaVersion, folderName); err != nil {
		if rollback != nil {
			if rollbackErr := rollback(); rollbackErr != nil {
				return fmt.Errorf("%w (failed to restore server folder: %v)", err, rollbackErr)
			}
		}
		return err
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

	if srv.PluginID != "" && srv.PluginID != "minecraft-java" && srv.PluginID != gamerecipes.ProviderID && m.Plugins != nil {
		host, err := m.Plugins.Get(srv.PluginID)
		if err != nil {
			return nil, err
		}
		includeSnapshots := false
		if len(srv.Configuration) > 0 {
			var conf map[string]any
			if json.Unmarshal(srv.Configuration, &conf) == nil {
				if v, ok := conf["includeSnapshots"].(bool); ok {
					includeSnapshots = v
				}
			}
		}
		var out struct {
			Versions []string `json:"versions"`
		}
		if err := host.Call(context.Background(), "create.options", map[string]any{
			"typeId": srv.TypeID,
			"params": map[string]any{"includeSnapshots": includeSnapshots},
		}, &out); err != nil {
			return nil, err
		}
		return out.Versions, nil
	}

	versions, err := loader.GetLoaderVersions(srv.Loader, loader.LoaderOptions{
		IncludeSnapshots: false,
		IncludeUnstable:  false,
	})
	if err != nil {
		return nil, err
	}

	return versions, nil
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

	versionFound := slices.Contains(versions, version)
	if !versionFound {
		return nil, "", fmt.Errorf("version %s is not available for loader %s", version, srv.Loader)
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

	root, err := m.serverRootByID(id)
	if err != nil {
		return "", err
	}

	if m.Plugins != nil && srv.PluginID != "" {
		release, err := m.AcquireStopped(id)
		if err != nil {
			return "", err
		}
		defer release()
		host, err := m.Plugins.Get(srv.PluginID)
		if err != nil {
			return "", err
		}
		if m.PluginContext == nil {
			return "", fmt.Errorf("plugin server context is unavailable")
		}
		input := m.PluginContext(srv)
		input.Version = version
		input.OperationID = operationID
		if input.Configuration == nil {
			input.Configuration = map[string]any{}
		}
		// Only propagate Configuration["version"] when the server configuration
		// or type schema already declares a "version" field (e.g. minecraft-java);
		// plugins with strict schemas (e.g. minecraft-bedrock) reject unknown keys.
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

	downloader, err := loader.GetLoaderContext(ctx, srv.Loader)
	if err != nil {
		return "", err
	}

	loadOptions, err := m.prepareLoaderOptions(srv.Loader, downloader, loader.LoaderOptions{
		Context:   ctx,
		MCVersion: version,
	}, version, srv.JavaVersion)
	if err != nil {
		return "", fmt.Errorf("version update failed: %w", err)
	}

	resolvedVersion, err := downloader.Load(loadOptions, root, nil)
	if err != nil {
		return "", fmt.Errorf("version update failed: %w", err)
	}

	if strings.TrimSpace(resolvedVersion) == "" {
		resolvedVersion = version
	}
	if err := m.Store.UpdateServerVersion(id, resolvedVersion); err != nil {
		return "", err
	}
	return resolvedVersion, nil
}

func validateSettings(next ServerSettings) error {
	name := strings.TrimSpace(next.Name)
	if name == "" {
		return fmt.Errorf("name is required")
	}
	if len([]rune(name)) < 3 {
		return fmt.Errorf("server name must be at least 3 characters")
	}
	if next.RAM < 512 || next.RAM > 262144 {
		return fmt.Errorf("ram must be between 512 and 262144 MB")
	}
	if !jvm.IsSupportedJavaVersion(next.JavaVersion) {
		return fmt.Errorf("invalid java version")
	}

	gamemode := strings.ToLower(strings.TrimSpace(next.Gamemode))
	if !validGameModes[gamemode] {
		return fmt.Errorf("invalid gamemode")
	}
	difficulty := strings.ToLower(strings.TrimSpace(next.Difficulty))
	if !validDifficulties[difficulty] {
		return fmt.Errorf("invalid difficulty")
	}
	if next.SpawnProtection < 0 {
		return fmt.Errorf("spawn-protection must be greater than or equal to 0")
	}

	if next.MaxPlayers < 1 || next.MaxPlayers > 1000 {
		return fmt.Errorf("max-players must be between 1 and 1000")
	}
	if next.ViewDistance < 2 || next.ViewDistance > 32 {
		return fmt.Errorf("view-distance must be between 2 and 32")
	}
	if next.SimulationDistance < 2 || next.SimulationDistance > 32 {
		return fmt.Errorf("simulation-distance must be between 2 and 32")
	}
	return nil
}

func formatBool(value bool) string {
	if value {
		return "true"
	}
	return "false"
}

func parseBoolOrDefault(value string, fallback bool) bool {
	normalized := strings.TrimSpace(strings.ToLower(value))
	if normalized == "true" {
		return true
	}
	if normalized == "false" {
		return false
	}
	return fallback
}

func parseIntOrDefault(value string, fallback int) int {
	parsed, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil {
		return fallback
	}
	return parsed
}

func parseVersionParts(value string) ([]int, bool) {
	normalized := strings.TrimSpace(strings.ToLower(value))
	normalized = strings.TrimPrefix(normalized, "v")
	if normalized == "" {
		return nil, false
	}

	parts := strings.Split(normalized, ".")
	parsed := make([]int, 0, len(parts))
	for _, part := range parts {
		digits := leadingDigits(part)
		if digits == "" {
			return nil, false
		}
		num, err := strconv.Atoi(digits)
		if err != nil {
			return nil, false
		}
		parsed = append(parsed, num)
	}
	return parsed, true
}

func leadingDigits(value string) string {
	for i, ch := range value {
		if ch < '0' || ch > '9' {
			return value[:i]
		}
	}
	return value
}

func compareVersions(left, right string) (int, bool) {
	lv, ok := parseVersionParts(left)
	if !ok {
		return 0, false
	}
	rv, ok := parseVersionParts(right)
	if !ok {
		return 0, false
	}

	maxLen := len(lv)
	if len(rv) > maxLen {
		maxLen = len(rv)
	}

	for i := 0; i < maxLen; i++ {
		l := 0
		r := 0
		if i < len(lv) {
			l = lv[i]
		}
		if i < len(rv) {
			r = rv[i]
		}
		if l > r {
			return 1, true
		}
		if l < r {
			return -1, true
		}
	}

	return 0, true
}

func isFutureVersion(candidate, current string) (bool, bool) {
	cmp, ok := compareVersions(candidate, current)
	if !ok {
		return false, false
	}
	return cmp > 0, true
}
