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
		if record.PluginID == "" || record.PluginID == minecraftJavaPluginID {
			if err := supervisor.SendCommand(record.ID, "save-off"); err != nil {
				return err
			}
			if err := supervisor.SendCommand(record.ID, "save-all flush"); err != nil {
				_ = supervisor.SendCommand(record.ID, "save-on")
				return err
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
		if record.PluginID == "" || record.PluginID == minecraftJavaPluginID {
			return supervisor.SendCommand(record.ID, "save-on")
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
			if metadata.PluginID == "minecraft-java" {
				input.Version = metadata.Version
				input.Loader = metadata.Loader
				input.JavaVersion = metadata.JavaVersion
				input.RAM = metadata.RAM
				input.CustomArgs = metadata.CustomArgs
			}
		} else if metadata.PluginID == "minecraft-java" {
			// Legacy archives have no runtime provenance. Preserve an existing target's
			// metadata, or require the explicit fields supplied for a new destination.
			if input.Version == "" || input.Loader == "" || input.RAM <= 0 {
				return fmt.Errorf("legacy archive has no runtime metadata; supply destination version, loader and RAM")
			}
			input.Configuration = map[string]any{}
			maps.Copy(input.Configuration, desired)
			input.Configuration["version"] = input.Version
			input.Configuration["loader"] = input.Loader
			input.Configuration["javaVersion"] = input.JavaVersion
			input.Configuration["ram"] = input.RAM
			input.Configuration["customArgs"] = input.CustomArgs
			input.Configuration["port"] = input.Port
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
		if metadata.PluginID == "minecraft-java" {
			target.Loader = input.Loader
			target.JavaVersion = input.JavaVersion
			target.RAM = input.RAM
			target.CustomArgs = input.CustomArgs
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

func builtinJavaDirectory(executable, cwd string, development bool) string {
	return seededPluginDirectory(executable, cwd, minecraftJavaPluginID, development)
}

func builtinBedrockDirectory(executable, cwd string, development bool) string {
	return seededPluginDirectory(executable, cwd, "minecraft-bedrock", development)
}
