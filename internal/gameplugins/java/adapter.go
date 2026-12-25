// Package java implements the default Minecraft Java adapter outside the daemon.
package java

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	sdk "github.com/andre-carbajal/NaviServer/plugin-sdk"
	"github.com/andre-carbajal/go-mcstatus"
	"naviserver/internal/addons"
	"naviserver/internal/domain"
	"naviserver/internal/gameplugins/iconassets"
	"naviserver/internal/jvm"
	"naviserver/internal/loader"
	"naviserver/internal/runner/strategy"
	"naviserver/internal/server"
)

var PluginVersion = "1.0.0"

const ID = "minecraft-java"

func Manifest() sdk.Manifest {
	return sdk.Manifest{
		SchemaVersion: sdk.SchemaVersion, ID: ID, Name: "Minecraft Java", Version: PluginVersion,
		NaviServerRange: ">=0.0.0", ProtocolMajor: sdk.ProtocolMajor, EntryPoint: entryPoint(),
		Icon:                "assets/" + iconassets.Java,
		PluginConfiguration: &sdk.Schema{Type: "object", Properties: map[string]sdk.Schema{"curseforgeKey": {Type: "string", Title: "CurseForge API key", Description: "Used to search and download CurseForge add-ons.", Secret: true}}},
		UI:                  []sdk.UIContribution{{ID: "create-java", Title: "Minecraft Java", Scope: "create", TypeID: ID, Path: "create.html", Resources: iconassets.JavaLoaderResourcePaths(), Operations: []string{"create.options"}}},
		Operations:          []sdk.OperationDescriptor{{Method: "create.options", Scope: "create", Permission: "admin"}},
		Platforms:           []sdk.Platform{{OS: "linux", Arch: "amd64"}, {OS: "linux", Arch: "arm64"}, {OS: "windows", Arch: "amd64"}, {OS: "windows", Arch: "arm64"}, {OS: "darwin", Arch: "amd64"}, {OS: "darwin", Arch: "arm64"}},
		Types: []sdk.ServerType{{
			ID: ID, Name: "Minecraft Java", Capabilities: sdk.Capabilities{Console: true, Files: true, Backups: true, Players: true, Addons: true},
			PortAllocations: []sdk.PortAllocation{{Name: "game", Protocol: "tcp", ConfigKey: "port", Primary: true}},
			Configuration:   sdk.Schema{Type: "object", Properties: map[string]sdk.Schema{"loader": {Type: "string", Default: "vanilla", Enum: []any{"vanilla", "paper", "fabric", "forge", "neoforge"}}, "version": {Type: "string"}, "port": {Type: "integer", Default: 25565}, "ram": {Type: "integer", Default: 2048}, "javaVersion": {Type: "integer"}, "customArgs": {Type: "string"}, "buildVersion": {Type: "string"}, "loaderVersion": {Type: "string"}, "installerVersion": {Type: "string"}, "includeSnapshots": {Type: "boolean"}, "includeUnstable": {Type: "boolean"}}},
		}},
	}
}
func ConsentRequirements() []sdk.ConsentRequirement {
	return []sdk.ConsentRequirement{{ID: "minecraft-eula", Title: "Minecraft EULA", URL: "https://www.minecraft.net/en-us/eula", Version: "current"}}
}
func consent(c sdk.ServerContext) bool {
	for _, r := range c.Consent {
		if r.ID == "minecraft-eula" && r.Version == "current" && r.AcceptedAt != "" && r.UserID != "" {
			return true
		}
	}
	return false
}

func reportProgress(ctx context.Context, c sdk.ServerContext, percent float64, message string) {
	if c.OperationID != "" {
		_ = sdk.ReportProgress(ctx, sdk.Progress{OperationID: c.OperationID, Percent: percent, Message: message})
	}
}

func text(c sdk.ServerContext, k, def string) string {
	if v, ok := c.Configuration[k].(string); ok && v != "" {
		return v
	}
	return def
}
func number(c sdk.ServerContext, k string, def int) int {
	if v, ok := c.Configuration[k].(float64); ok {
		return int(v)
	}
	if v, ok := c.Configuration[k].(int); ok {
		return v
	}
	return def
}
func normalized(c sdk.ServerContext) sdk.ServerContext {
	c.Loader = text(c, "loader", c.Loader)
	if c.Loader == "" {
		c.Loader = "vanilla"
	}
	c.Version = text(c, "version", c.Version)
	c.Port = number(c, "port", c.Port)
	if c.Port == 0 {
		c.Port = 25565
	}
	c.RAM = number(c, "ram", c.RAM)
	if c.RAM == 0 {
		c.RAM = 2048
	}
	c.JavaVersion = number(c, "javaVersion", c.JavaVersion)
	c.CustomArgs = text(c, "customArgs", c.CustomArgs)
	return c
}
func options(c sdk.ServerContext) loader.LoaderOptions {
	snaps, _ := c.Configuration["includeSnapshots"].(bool)
	unstable, _ := c.Configuration["includeUnstable"].(bool)
	return loader.LoaderOptions{MCVersion: c.Version, IncludeSnapshots: snaps, IncludeUnstable: unstable, BuildVersion: text(c, "buildVersion", ""), LoaderVersion: text(c, "loaderVersion", ""), InstallerVersion: text(c, "installerVersion", "")}
}
func validate(c sdk.ServerContext) error {
	for _, key := range []string{"port", "ram", "javaVersion"} {
		if v, ok := c.Configuration[key]; ok {
			switch n := v.(type) {
			case float64:
				if n != float64(int(n)) {
					return fmt.Errorf("%s must be integer", key)
				}
			case int:
			default:
				return fmt.Errorf("%s must be integer", key)
			}
		}
	}

	if c.Port < 1 || c.Port > 65535 {
		return errors.New("port must be between 1 and 65535")
	}
	if c.RAM < 512 {
		return errors.New("RAM must be at least 512 MB")
	}
	if c.JavaVersion != 0 && !jvm.IsSupportedJavaVersion(c.JavaVersion) {
		return errors.New("unsupported Java version")
	}
	_, err := loader.GetLoader(c.Loader)
	return err
}
func eula(dir string) bool {
	b, err := os.ReadFile(filepath.Join(dir, "eula.txt"))
	if err != nil {
		return false
	}
	accepted := false
	for line := range strings.SplitSeq(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if ok && strings.TrimSpace(key) == "eula" {
			accepted = strings.EqualFold(strings.TrimSpace(value), "true")
		}
	}
	return accepted
}

func stageEULA(dir string, update bool) error {
	path := filepath.Join(dir, "eula.txt")
	if !update {
		return os.WriteFile(path, []byte("eula=true\n"), 0600)
	}
	if _, err := os.Stat(path); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}
	return os.WriteFile(path, []byte("eula=false\n"), 0600)
}

func ensureJava(ctx context.Context, c sdk.ServerContext) (string, error) {
	if c.RuntimesPath == "" {
		return "", errors.New("runtimesPath is required")
	}
	m := jvm.NewManager(c.RuntimesPath)
	m.Context = ctx
	return m.EnsureJava(jvm.ResolveJavaVersion(c.Version, c.JavaVersion))
}
func Handle(ctx context.Context, method string, raw json.RawMessage) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if method == "restore.prepare" {
		var restore sdk.RestoreContext
		if err := json.Unmarshal(raw, &restore); err != nil {
			return nil, err
		}
		return prepareRestore(restore)
	}
	if method == "handshake" {
		return Manifest(), nil
	}
	if method == "reconcile" {
		return map[string]bool{"ack": true}, nil
	}
	if method == "consent.requirements" {
		return ConsentRequirements(), nil
	}
	if method == "create.options" {
		var request struct {
			TypeID string `json:"typeId"`
			Params struct {
				Loader           string `json:"loader"`
				Version          string `json:"version"`
				IncludeSnapshots bool   `json:"includeSnapshots"`
				IncludeUnstable  bool   `json:"includeUnstable"`
			} `json:"params"`
		}
		if err := json.Unmarshal(raw, &request); err != nil {
			return nil, err
		}
		if request.TypeID != ID {
			return nil, errors.New("invalid creation type")
		}
		if request.Params.Loader == "" {
			request.Params.Loader = "vanilla"
		}
		metadata, err := loader.GetLoaderMetadata(request.Params.Loader, loader.LoaderOptions{Context: ctx, MCVersion: request.Params.Version, IncludeSnapshots: request.Params.IncludeSnapshots, IncludeUnstable: request.Params.IncludeUnstable})
		if err != nil {
			return nil, err
		}
		if request.Params.Loader == "paper" && len(metadata.BuildVersions) == 0 {
			return nil, errors.New("provider returned no compatible builds")
		}
		if request.Params.Loader != "vanilla" && request.Params.Loader != "paper" && len(metadata.LoaderVersions) == 0 {
			return nil, errors.New("provider returned no compatible loader versions")
		}
		return map[string]any{"loaders": loader.GetAvailableLoaders(), "metadata": metadata}, nil
	}
	if method == "provider.loaders" {
		return loader.GetAvailableLoaders(), nil
	}
	var c sdk.ServerContext
	if err := json.Unmarshal(raw, &c); err != nil {
		return nil, err
	}
	c = normalized(c)
	if strings.HasPrefix(method, "addons.") {
		return handleAddons(ctx, method, c, raw)
	}
	switch method {
	case "settings.get":
		return server.ReadAdapterSettings(&domain.Server{ID: c.ServerID, Name: text(c, "name", c.ServerID), RAM: c.RAM, CustomArgs: c.CustomArgs, Loader: c.Loader, Version: c.Version, JavaVersion: c.JavaVersion}, c.Directory)
	case "settings.apply":
		if c.Status != "STOPPED" {
			return nil, errors.New("server must be stopped to update settings")
		}
		var params struct {
			Request server.ServerSettings `json:"request"`
		}
		if err := json.Unmarshal(raw, &params); err != nil {
			return nil, err
		}
		return nil, server.ApplyAdapterSettings(c.Directory, params.Request)
	case "configuration.apply":
		if err := applyProperties(c); err != nil {
			return nil, err
		}
		return c.Configuration, nil
	case "configuration.validate":
		if err := validate(c); err != nil {
			return nil, err
		}
		conf := c.Configuration
		if conf == nil {
			conf = map[string]any{}
		}
		conf["loader"] = c.Loader
		conf["version"] = c.Version
		conf["port"] = c.Port
		conf["ram"] = c.RAM
		return conf, nil
	case "provider.versions":
		opt := options(c)
		opt.Context = ctx
		return loader.GetLoaderVersions(c.Loader, opt)
	case "provider.metadata":
		opt := options(c)
		opt.Context = ctx
		return loader.GetLoaderMetadata(c.Loader, opt)
	case "execution.plan":
		if err := validate(c); err != nil {
			return nil, err
		}
		if !eula(c.Directory) {
			return nil, errors.New("Minecraft EULA must be accepted in eula.txt before launch")
		}
		javaPath, err := ensureJava(ctx, c)
		if err != nil {
			return nil, err
		}
		cmd, err := strategy.GetRunner(c.Loader).BuildCommand(javaPath, c.Directory, c.RAM, c.CustomArgs)
		if err != nil {
			return nil, err
		}
		return sdk.ExecutionPlan{Executable: cmd.Path, Args: cmd.Args[1:], Directory: c.Directory, Endpoints: []sdk.Endpoint{{Name: "game", Protocol: "tcp", Port: c.Port}}, Stop: sdk.StopPlan{Command: "stop", TimeoutSeconds: 30}, ReadyPattern: `Done \(`}, nil
	case "provision.install", "provision.update":
		if err := validate(c); err != nil {
			return nil, err
		}
		if !consent(c) {
			return nil, errors.New("Minecraft EULA consent receipt required before download")
		}
		if c.Version == "" {
			return nil, errors.New("Minecraft version is required")
		}
		parent := filepath.Dir(c.Directory)
		if err := os.MkdirAll(parent, 0700); err != nil {
			return nil, err
		}
		stage, err := os.MkdirTemp(parent, ".java-stage-")
		if err != nil {
			return nil, err
		}
		defer os.RemoveAll(stage)
		update := method == "provision.update"
		progress := func(percent float64, message string) {
			if update {
				percent = 25 + percent*0.6
			}
			reportProgress(ctx, c, percent, message)
		}
		progress(5, "Preparing installation")
		if update {
			if err = copyExisting(ctx, c.Directory, stage); err != nil {
				return nil, err
			}
			progress(20, "Copying existing server data")
		} else {
			if entries, e := os.ReadDir(c.Directory); e == nil && len(entries) > 0 {
				return nil, errors.New("install directory must be empty; use import")
			} else if e != nil && !os.IsNotExist(e) {
				return nil, e
			}
		}
		javaPath, err := ensureJava(ctx, c)
		if err != nil {
			return nil, err
		}
		progress(35, "Preparing Java runtime")
		l, err := loader.GetLoaderContext(ctx, c.Loader)
		if err != nil {
			return nil, err
		}
		opt := options(c)
		opt.Context = ctx
		opt.JavaPath = javaPath
		if _, err = l.Load(opt, stage, nil); err != nil {
			return nil, err
		}
		progress(80, "Downloading game files")
		if err = ctx.Err(); err != nil {
			return nil, err
		}
		if err = stageEULA(stage, update); err != nil {
			return nil, err
		}
		if update {
			progress(95, "Applying version update")
			rollback := stage + "-previous"
			if err = os.Rename(c.Directory, rollback); err != nil {
				return nil, err
			}
			if err = os.Rename(stage, c.Directory); err != nil {
				if e := os.Rename(rollback, c.Directory); e != nil {
					return nil, fmt.Errorf("replace failed: %v; rollback failed: %w", err, e)
				}
				return nil, err
			}
			if err = os.RemoveAll(rollback); err != nil {
				return nil, err
			}
		} else {
			if err = os.Remove(c.Directory); err != nil && !os.IsNotExist(err) {
				return nil, err
			}
			if err = os.Rename(stage, c.Directory); err != nil {
				return nil, err
			}
		}
		progress(100, "Installation complete")
		return sdk.ProvisionResult{Version: c.Version, Configuration: c.Configuration}, nil
	case "provision.import":
		reportProgress(ctx, c, 10, "Validating existing installation")
		if _, err := strategy.GetRunner(c.Loader).BuildCommand("java", c.Directory, c.RAM, c.CustomArgs); err != nil {
			return nil, err
		}
		conf := c.Configuration
		if conf == nil {
			conf = map[string]any{}
		}
		conf["loader"] = c.Loader
		conf["version"] = c.Version
		conf["ram"] = c.RAM
		conf["javaVersion"] = c.JavaVersion
		conf["customArgs"] = c.CustomArgs
		if data, e := os.ReadFile(filepath.Join(c.Directory, "server.properties")); e == nil {
			for line := range strings.SplitSeq(string(data), "\n") {
				kv := strings.SplitN(line, "=", 2)
				if len(kv) == 2 && strings.TrimSpace(kv[0]) == "server-port" {
					port, e := strconv.Atoi(strings.TrimSpace(kv[1]))
					if e != nil || port < 1 || port > 65535 {
						return nil, errors.New("invalid imported server-port")
					}
					conf["port"] = port
				}
			}
		}
		reportProgress(ctx, c, 100, "Import complete")
		return sdk.ProvisionResult{Version: c.Version, Configuration: conf}, nil
	case "backup.policy":
		return sdk.BackupPolicy{Includes: []string{"."}, Excludes: []string{"logs", "crash-reports", ".naviserver"}}, nil
	case sdk.MethodPrepareOnlineBackup:
		return sdk.OnlineBackupHookResult{
			Handled:          true,
			Commands:         []string{"save-off", "save-all flush"},
			WaitMilliseconds: 1500,
		}, nil
	case sdk.MethodFinalizeOnlineBackup:
		return sdk.OnlineBackupHookResult{
			Handled:  true,
			Commands: []string{"save-on"},
		}, nil
	case "metrics", "players":
		server, err := mcstatus.NewJavaServer(fmt.Sprintf("127.0.0.1:%d", c.Port))
		if err != nil {
			return nil, err
		}
		status, err := server.Status()
		if err != nil {
			return nil, err
		}
		s, ok := status.(*mcstatus.JavaStatusResponse)
		if !ok {
			return nil, errors.New("unexpected Java status response")
		}
		players := []sdk.Player{}
		for _, p := range s.Players.Sample {
			players = append(players, sdk.Player{Name: p.Name, ID: p.ID})
		}
		return sdk.Metrics{Players: &sdk.PlayerStats{Online: s.Players.Online, Max: s.Players.Max, Players: players}}, nil
	default:
		return nil, fmt.Errorf("unsupported method %q on %s/%s", method, runtime.GOOS, runtime.GOARCH)
	}
}

func copyExisting(ctx context.Context, src, dst string) error {
	return filepath.WalkDir(src, func(path string, d os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if e = ctx.Err(); e != nil {
			return e
		}
		rel, e := filepath.Rel(src, path)
		if e != nil || rel == "." {
			return e
		}
		if d.Type()&os.ModeSymlink != 0 {
			return errors.New("symlink installation updates are unsupported")
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0700)
		}
		info, e := d.Info()
		if e != nil {
			return e
		}
		in, e := os.Open(path)
		if e != nil {
			return e
		}
		defer in.Close()
		out, e := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, info.Mode().Perm())
		if e != nil {
			return e
		}
		_, e = io.Copy(out, in)
		closeErr := out.Close()
		if e != nil {
			return e
		}
		return closeErr
	})
}

// Addon request fields live beside the standard ServerContext fields.
func handleAddons(ctx context.Context, method string, c sdk.ServerContext, raw json.RawMessage) (any, error) {
	var p struct {
		Query               string          `json:"query"`
		Source              string          `json:"source"`
		Offset              int             `json:"offset"`
		Limit               int             `json:"limit"`
		GameVersion         string          `json:"gameVersion"`
		Categories          []string        `json:"categories"`
		ReleaseTypes        []string        `json:"releaseTypes"`
		AddonID             string          `json:"addonId"`
		Disabled            bool            `json:"disabled"`
		IncludeDependencies bool            `json:"includeDependencies"`
		Request             json.RawMessage `json:"request"`
		Status              string          `json:"status"`
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, err
	}
	curseForgeKey, _ := c.PluginConfiguration["curseforgeKey"].(string)
	mgr := addons.NewAdapterManager(&domain.Server{ID: c.ServerID, Loader: c.Loader, Version: c.Version, Status: c.Status}, c.Directory, curseForgeKey, nil)
	switch method {
	case "addons.list":
		return mgr.ListAddons(ctx, c.ServerID)
	case "addons.sync":
		return mgr.SyncAddons(ctx, c.ServerID)
	case "addons.categories":
		return mgr.ListAddonCategories(ctx, c.ServerID, p.Source)
	case "addons.search":
		return mgr.SearchAddonsWithOptions(ctx, c.ServerID, addons.SearchRequest{
			Query:        p.Query,
			Source:       p.Source,
			Offset:       p.Offset,
			Limit:        p.Limit,
			GameVersion:  p.GameVersion,
			Categories:   p.Categories,
			ReleaseTypes: p.ReleaseTypes,
		})
	case "addons.versions":
		var r addons.VersionsRequest
		if err := json.Unmarshal(p.Request, &r); err != nil {
			return nil, err
		}
		return mgr.ListAddonVersions(ctx, c.ServerID, r)
	case "addons.preview":
		var r addons.InstallPreviewRequest
		if err := json.Unmarshal(p.Request, &r); err != nil {
			return nil, err
		}
		return mgr.PreviewInstallAddon(ctx, c.ServerID, r)
	case "addons.install":
		var r addons.InstallRequest
		if err := json.Unmarshal(p.Request, &r); err != nil {
			return nil, err
		}
		return nil, mgr.InstallAddon(ctx, c.ServerID, r)
	case "addons.delete":
		return nil, mgr.DeleteAddon(c.ServerID, p.AddonID)
	case "addons.disable":
		return nil, mgr.SetAddonDisabled(c.ServerID, p.AddonID, p.Disabled)
	case "addons.update":
		return nil, mgr.UpdateAddon(ctx, c.ServerID, p.AddonID, p.IncludeDependencies)
	case "addons.update-all":
		return mgr.UpdateAllAddons(ctx, c.ServerID, p.IncludeDependencies)
	case "addons.update-server-version":
		return mgr.UpdateAddonsForServerVersion(ctx, c.ServerID, p.IncludeDependencies)
	default:
		return nil, fmt.Errorf("unsupported addon operation %q", method)
	}
}
func applyProperties(c sdk.ServerContext) error {
	if err := validate(c); err != nil {
		return err
	}
	path := filepath.Join(c.Directory, "server.properties")
	b, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	lines := strings.Split(string(b), "\n")
	seen := false
	for i, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		kv := strings.SplitN(line, "=", 2)
		if len(kv) == 2 && strings.TrimSpace(kv[0]) == "server-port" {
			lines[i] = fmt.Sprintf("server-port=%d", c.Port)
			seen = true
		}
	}
	if !seen {
		lines = append(lines, fmt.Sprintf("server-port=%d", c.Port))
	}
	tmp, err := os.CreateTemp(c.Directory, ".properties-")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err = tmp.WriteString(strings.Join(lines, "\n")); err != nil {
		tmp.Close()
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}

func entryPoint() string {
	if runtime.GOOS == "windows" {
		return "minecraft-java.exe"
	}
	return "minecraft-java"
}

func prepareRestore(r sdk.RestoreContext) (sdk.ProvisionResult, error) {
	if r.Status != "STOPPED" {
		return sdk.ProvisionResult{}, errors.New("server must be stopped to prepare restore")
	}
	config := map[string]any{}
	maps.Copy(config, r.Configuration)
	targetPort := r.Port
	if targetPort == 0 && r.TargetConfiguration != nil {
		if v, ok := r.TargetConfiguration["port"]; ok {
			switch n := v.(type) {
			case float64:
				if n != float64(int(n)) {
					return sdk.ProvisionResult{}, errors.New("invalid restore target port")
				}
				targetPort = int(n)
			case int:
				targetPort = n
			default:
				return sdk.ProvisionResult{}, errors.New("invalid restore target port")
			}
		}
	}
	if targetPort < 1 || targetPort > 65535 {
		return sdk.ProvisionResult{}, errors.New("restore target port must be between 1 and 65535")
	}
	config["port"] = targetPort
	if r.Version != "" {
		config["version"] = r.Version
	}
	if r.Loader != "" {
		config["loader"] = r.Loader
	}
	c := r.ServerContext
	c.Configuration = config
	c.Port = targetPort
	c = normalized(c)
	if err := validate(c); err != nil {
		return sdk.ProvisionResult{}, err
	}
	if _, err := strategy.GetRunner(c.Loader).BuildCommand("java", c.Directory, c.RAM, c.CustomArgs); err != nil {
		return sdk.ProvisionResult{}, fmt.Errorf("restored Java runtime incomplete: %w", err)
	}
	if err := applyProperties(c); err != nil {
		return sdk.ProvisionResult{}, err
	}
	config["loader"] = c.Loader
	config["version"] = c.Version
	config["ram"] = c.RAM
	config["javaVersion"] = c.JavaVersion
	config["customArgs"] = c.CustomArgs
	return sdk.ProvisionResult{Version: c.Version, Configuration: config}, nil
}
