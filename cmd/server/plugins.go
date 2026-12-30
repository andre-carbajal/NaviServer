package main

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"naviserver/internal/backup"
	"naviserver/internal/config"
	"naviserver/internal/domain"
	"naviserver/internal/logging"
	"naviserver/internal/operations"
	"naviserver/internal/plugins"
	gamerecipes "naviserver/internal/recipes"
	"naviserver/internal/runner"
	"naviserver/internal/server"
	"naviserver/internal/storage"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	sdk "github.com/andre-carbajal/naviserver-plugin-sdk"
)

const minecraftJavaPluginID = "minecraft-java"

func configurePlugins(ctx context.Context, root string, manager *server.Manager, supervisor *runner.Supervisor, backups *backup.Manager, store *storage.GormStore) (*plugins.Manager, error) {
	platform, err := plugins.NewManager(filepath.Join(root, "plugins"))
	if err != nil {
		return nil, err
	}
	if err = platform.UseInventoryStore(store); err != nil {
		return nil, err
	}
	recipeStore, err := gamerecipes.NewStore(filepath.Join(root, "recipes"))
	if err != nil {
		return nil, err
	}
	platform.SetRecipeStore(recipeStore)
	manager.Jobs, err = operations.NewPersistent(ctx, store)
	if err != nil {
		return nil, fmt.Errorf("load operation journal: %w", err)
	}
	platform.ConfigureHost = func(host *plugins.Host) {
		host.Progress = manager.Jobs.Progress
		id := host.Manifest.ID
		host.Contexts = func() []sdk.ServerContext {
			records, _ := store.ServersForPlugin(id)
			result := []sdk.ServerContext{}
			for i := range records {
				result = append(result, supervisor.Context(&records[i]))
			}
			return result
		}
		host.CoreMethods = []string{"core.server.stats", "core.server.command"}
		host.CoreService = pluginCoreService(id, platform, store, supervisor)
	}
	platform.Snapshot = snapshotCallback(root, supervisor, store)
	platform.RecoverSnapshot = snapshotRecovery(root, supervisor, store)
	if err = platform.RecoverTransactions(ctx); err != nil {
		return nil, fmt.Errorf("recover plugin package activation: %w", err)
	}
	for _, record := range platform.List() {
		host, err := platform.Get(record.Manifest.ID)
		if err == nil {
			platform.ConfigureHost(host)
		}
	}
	platform.CanUpdate = func(id string) error {
		records, err := store.ServersForPlugin(id)
		if err != nil {
			return err
		}
		for _, record := range records {
			if record.Status != "STOPPED" || supervisor.IsRunning(record.ID) {
				return fmt.Errorf("plugin update deferred until every associated server is stopped")
			}
		}
		return nil
	}
	executable, _ := os.Executable()
	cwd, _ := os.Getwd()
	devMode := config.IsDev()
	for _, official := range plugins.OfficialPlugins() {
		if !official.Seed {
			continue
		}
		if official.Required {
			if err = platform.MarkRequired(official.ID); err != nil {
				return nil, fmt.Errorf("protect required plugin %s: %w", official.ID, err)
			}
		}
		dir := seededPluginDirectory(executable, cwd, official.ID, devMode)
		manifestPath := filepath.Join(dir, "manifest.json")
		raw, readErr := os.ReadFile(manifestPath)
		if readErr != nil {
			logging.Component("plugin").Warn("seeded official plugin package unavailable; in source dev run scripts/prepare-dev-plugins.sh", "plugin", official.ID, "path", dir, "error", readErr)
			continue
		}
		var manifest sdk.Manifest
		if err = json.Unmarshal(raw, &manifest); err != nil {
			return nil, fmt.Errorf("parse seeded plugin %s manifest: %w", official.ID, err)
		}
		if err = sdk.ValidateManifest(manifest); err != nil {
			return nil, fmt.Errorf("validate seeded plugin %s manifest: %w", official.ID, err)
		}
		if manifest.ID != official.ID {
			return nil, fmt.Errorf("seeded plugin %s manifest identity mismatch: got %q", official.ID, manifest.ID)
		}
		if _, statErr := os.Stat(filepath.Join(dir, filepath.FromSlash(manifest.EntryPoint))); statErr != nil {
			logging.Component("plugin").Warn("seeded official plugin entrypoint unavailable; in source dev run scripts/prepare-dev-plugins.sh", "plugin", official.ID, "path", dir, "error", statErr)
			continue
		}
		if err = platform.RegisterSeeded(manifest, dir, official.Repository); err != nil {
			return nil, err
		}
	}
	if err = store.MigrateSettingToPluginConfiguration("curseforge_api_key", minecraftJavaPluginID, "curseforgeKey"); err != nil {
		return nil, fmt.Errorf("migrate CurseForge plugin configuration: %w", err)
	}
	if err = store.MigrateJavaAssociations(); err != nil {
		return nil, err
	}
	manager.Plugins = platform
	if err := manager.RecoverRecipeProvisioning(); err != nil {
		return nil, fmt.Errorf("recover recipe provisioning: %w", err)
	}
	manager.AcquireStopped = supervisor.AcquireStopped
	manager.PluginContext = supervisor.Context
	supervisor.Plugins = platform
	platform.CanRemove = func(id string) error {
		records, err := store.ServersForPlugin(id)
		if err != nil {
			return err
		}
		if len(records) > 0 {
			return fmt.Errorf("plugin still has associated servers")
		}
		return nil
	}

	backups.AcquireStopped = supervisor.AcquireStopped
	backups.IsServerRunning = supervisor.IsRunning
	backups.SendCommand = supervisor.SendCommand
	backups.PrepareOnlineBackup = func(ctx context.Context, record *domain.Server) error {
		if record.PluginID != "" {
			if host, err := platform.Get(record.PluginID); err == nil {
				res, handled, hookErr := host.PrepareOnlineBackup(ctx, supervisor.Context(record))
				if hookErr != nil {
					return hookErr
				}
				if handled {
					for _, cmd := range res.Commands {
						if err := supervisor.SendCommand(record.ID, cmd); err != nil {
							return err
						}
					}
					if res.WaitMilliseconds > 0 {
						timer := time.NewTimer(time.Duration(res.WaitMilliseconds) * time.Millisecond)
						defer timer.Stop()
						select {
						case <-ctx.Done():
							return ctx.Err()
						case <-timer.C:
						}
					}
					return nil
				}
			}
		}
		return nil
	}
	backups.FinalizeOnlineBackup = func(ctx context.Context, record *domain.Server) error {
		if record.PluginID != "" {
			if host, err := platform.Get(record.PluginID); err == nil {
				res, handled, hookErr := host.FinalizeOnlineBackup(ctx, supervisor.Context(record))
				if hookErr != nil {
					return hookErr
				}
				if handled {
					for _, cmd := range res.Commands {
						if err := supervisor.SendCommand(record.ID, cmd); err != nil {
							return err
						}
					}
					return nil
				}
			}
		}
		return nil
	}
	backups.AcquirePlugin = platform.Acquire
	backups.Policy = func(ctx context.Context, record *domain.Server) (backup.BackupSelection, error) {
		if record.PluginID == "" {
			return backup.BackupSelection{}, nil
		}
		host, err := platform.Get(record.PluginID)
		if err != nil {
			return backup.BackupSelection{}, err
		}
		var policy sdk.BackupPolicy
		if err = host.Call(ctx, "backup.policy", supervisor.Context(record), &policy); err != nil {
			return backup.BackupSelection{}, err
		}
		selection := backup.BackupSelection{Includes: policy.Includes, Excludes: policy.Excludes}
		hooks := func(actions []sdk.Action) func(context.Context) error {
			if len(actions) == 0 {
				return nil
			}
			return func(ctx context.Context) error {
				for _, action := range actions {
					var result any
					if err := host.Call(ctx, action.Method, action.Params, &result); err != nil {
						return err
					}
				}
				return nil
			}
		}
		selection.Before = hooks(policy.Before)
		selection.After = hooks(policy.After)
		return selection, backup.ValidateSelection(selection)
	}
	backups.PrepareNewRuntime = func(ctx context.Context, target *domain.Server, stage string, metadata backup.RestoreMetadata) error {
		full := len(metadata.Includes) == 0
		for _, pattern := range metadata.Includes {
			if pattern == "." || pattern == "**" {
				full = true
			}
		}
		if full {
			return nil
		}
		records, err := store.ServersForPlugin(target.PluginID)
		if err != nil {
			return err
		}
		for i := range records {
			record := &records[i]
			if record.TypeID == target.TypeID && record.Version == target.Version {
				release, err := supervisor.AcquireStoppedUnderPluginLease(record.ID)
				if err != nil {
					continue
				}
				current, err := store.GetServerByID(record.ID)
				if err != nil || current == nil || current.PluginID != target.PluginID || current.TypeID != target.TypeID || current.Version != target.Version {
					release()
					continue
				}
				err = backup.PreserveRuntime(supervisor.Context(current).Directory, stage, metadata)
				release()
				return err
			}
		}
		return fmt.Errorf("data-only archive needs an existing compatible runtime; provision a destination with explicit consent, then restore into it")
	}
	backups.PrepareRestore = func(ctx context.Context, target *domain.Server, stage string, metadata backup.RestoreMetadata) error {
		host, err := platform.Get(target.PluginID)
		if err != nil {
			return err
		}
		input := supervisor.Context(target)
		desired := input.Configuration
		input.Directory = stage
		input.Status = "STOPPED"
		if metadata.HasMetadata {
			input.Configuration = map[string]any{}
			if len(metadata.Configuration) > 0 {
				if err = json.Unmarshal(metadata.Configuration, &input.Configuration); err != nil {
					return err
				}
			}
			if metadata.Version != "" {
				input.Version = metadata.Version
			}
		} else {
			if input.Version == "" {
				return fmt.Errorf("archive has no runtime metadata; supply destination version")
			}
			input.Configuration = map[string]any{}
			maps.Copy(input.Configuration, desired)
			input.Configuration["version"] = input.Version
			if input.Port > 0 {
				input.Configuration["port"] = input.Port
			}
		}
		var result sdk.ProvisionResult
		if err = host.Call(ctx, "restore.prepare", sdk.RestoreContext{ServerContext: input, TargetConfiguration: desired}, &result); err != nil {
			return err
		}
		raw, err := json.Marshal(result.Configuration)
		if err != nil {
			return err
		}
		target.Configuration = raw
		target.ConfigurationRevision++
		if result.Version != "" {
			target.Version = result.Version
		}
		return nil
	}
	backups.ValidateRestore = func(ctx context.Context, record *domain.Server) error {
		host, err := platform.Get(record.PluginID)
		if err != nil {
			return err
		}
		input := supervisor.Context(record)
		for _, item := range host.Manifest.Types {
			if item.ID == record.TypeID {
				return sdk.ValidateConfiguration(item.Configuration, input.Configuration)
			}
		}
		return fmt.Errorf("backup server type unavailable")
	}
	updateCheckEnabled := true
	if raw, err := store.GetSetting("plugin_update_check_enabled"); err == nil {
		updateCheckEnabled = !strings.EqualFold(strings.TrimSpace(raw), "false")
	}
	updateCheckInterval := 24
	if raw, err := store.GetSetting("plugin_update_check_interval_hours"); err == nil {
		if parsed, convErr := strconv.Atoi(strings.TrimSpace(raw)); convErr == nil && parsed >= 1 && parsed <= 8760 {
			updateCheckInterval = parsed
		}
	}
	platform.SetUpdateCheckConfig(updateCheckEnabled, updateCheckInterval)
	go platform.RunUpdates(ctx)
	return platform, nil
}

// Production packages resolve beside the daemon. IDE/go-run binaries live in
// temporary directories, so explicit development mode can use a prepared local
// package without compiling code or downloading anything during startup.
func seededPluginDirectory(executable, cwd, id string, development bool) string {
	adjacent := filepath.Join(filepath.Dir(executable), "plugins", id)
	if !development {
		return adjacent
	}
	if _, err := os.Stat(filepath.Join(adjacent, "manifest.json")); err == nil {
		return adjacent
	}
	entry := id
	if runtime.GOOS == "windows" {
		entry += ".exe"
	}
	if _, err := os.Stat(filepath.Join(adjacent, entry)); err == nil {
		return adjacent
	}
	if _, err := os.Stat(filepath.Join(cwd, "go.mod")); err != nil {
		return adjacent
	}
	if _, err := os.Stat(filepath.Join(cwd, "cmd", "server", "main.go")); err != nil {
		return adjacent
	}
	return filepath.Join(cwd, "dist", "dev", "plugins", id)
}

type pluginTunnelHook struct {
	platform   *plugins.Manager
	supervisor *runner.Supervisor
}

func (h *pluginTunnelHook) DescribeServerTunnel(ctx context.Context, srv *domain.Server) (sdk.TunnelDescriptor, bool) {
	if h == nil || h.platform == nil || h.supervisor == nil || srv == nil || srv.PluginID == "" {
		return sdk.TunnelDescriptor{}, false
	}
	host, err := h.platform.Get(srv.PluginID)
	if err != nil {
		return sdk.TunnelDescriptor{}, false
	}
	var desc sdk.TunnelDescriptor
	if err := host.Call(ctx, sdk.MethodTunnelDescribe, h.supervisor.Context(srv), &desc); err == nil {
		return desc, true
	}
	for _, st := range host.Manifest.Types {
		if st.ID == srv.TypeID {
			return sdk.TunnelDescriptor{Supported: st.Capabilities.Tunnels, LocalPort: srv.Port}, true
		}
	}
	return sdk.TunnelDescriptor{}, false
}

func (h *pluginTunnelHook) SyncServerTunnel(ctx context.Context, srv *domain.Server, provider string, active bool, publicAddr string, localPort int) error {
	if h == nil || h.platform == nil || h.supervisor == nil || srv == nil || srv.PluginID == "" {
		return nil
	}
	host, err := h.platform.Get(srv.PluginID)
	if err != nil {
		return err
	}
	req := sdk.TunnelSyncRequest{
		ServerContext: h.supervisor.Context(srv),
		Provider:      provider,
		Active:        active,
		PublicAddress: publicAddr,
		LocalPort:     localPort,
	}
	var res sdk.TunnelSyncResult
	return host.Call(ctx, sdk.MethodTunnelSync, req, &res)
}

func pluginCoreService(pluginID string, platform *plugins.Manager, store *storage.GormStore, supervisor *runner.Supervisor) sdk.Handler {
	return func(_ context.Context, method string, raw json.RawMessage) (any, error) {
		if store == nil || supervisor == nil {
			return nil, fmt.Errorf("core server service unavailable")
		}
		var req struct {
			ServerID string `json:"serverId"`
			Command  string `json:"command"`
		}
		if len(raw) > 0 && json.Unmarshal(raw, &req) != nil {
			return nil, fmt.Errorf("invalid core request payload")
		}
		serverID := strings.TrimSpace(req.ServerID)
		if serverID == "" {
			return nil, fmt.Errorf("serverId is required")
		}
		srv, err := store.GetServerByID(serverID)
		if err != nil || srv == nil {
			return nil, fmt.Errorf("server not found")
		}
		if !pluginOwnsServer(pluginID, platform, srv) {
			return nil, fmt.Errorf("forbidden: server belongs to another plugin")
		}
		switch method {
		case "core.server.stats":
			return map[string]any{
				"serverId": srv.ID,
				"status":   srv.Status,
				"running":  supervisor.IsRunning(srv.ID),
			}, nil
		case "core.server.command":
			cmd := strings.TrimSpace(req.Command)
			if cmd == "" || len(cmd) > 512 || strings.ContainsAny(cmd, "\r\n\x00") {
				return nil, fmt.Errorf("invalid server command")
			}
			if err := supervisor.SendCommand(srv.ID, cmd); err != nil {
				return nil, err
			}
			return map[string]any{"accepted": true}, nil
		default:
			return nil, &sdk.RPCError{Code: -32601, Message: "core service not available"}
		}
	}
}

func pluginOwnsServer(pluginID string, platform *plugins.Manager, srv *domain.Server) bool {
	if srv == nil || pluginID == "" {
		return false
	}
	if srv.PluginID == pluginID {
		return true
	}
	if srv.PluginID == gamerecipes.ProviderID && platform != nil {
		ref := gamerecipes.Ref{ID: srv.RecipeID, Version: srv.RecipeVersion, Digest: srv.RecipeDigest}
		provider, err := platform.ResolveRecipeProvider(ref)
		return err == nil && provider != nil && provider.Record.Manifest.ID == pluginID
	}
	return false
}
