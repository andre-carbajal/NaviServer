package runner

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os/exec"
	"time"

	sdk "github.com/andre-carbajal/NaviServer/plugin-sdk"
	"github.com/google/uuid"
	"naviserver/internal/containerexec"
	"naviserver/internal/domain"
	gamerecipes "naviserver/internal/recipes"
	"naviserver/internal/storage"
)

type containerRuntime interface {
	Capabilities(context.Context) (containerexec.Capabilities, error)
	Create(context.Context, containerexec.Ownership, sdk.ContainerPlan, string, string) (string, error)
	Install(context.Context, containerexec.Ownership, sdk.ContainerPlan, string) ([]byte, error)
	FindOwned(context.Context, containerexec.Ownership) (containerexec.ContainerInfo, bool, error)
	FindServer(context.Context, string) (containerexec.ContainerInfo, bool, error)
	AttachCommand(context.Context, string, containerexec.Ownership, bool) (*exec.Cmd, error)
	InspectOwned(context.Context, string, containerexec.Ownership) (containerexec.ContainerInfo, error)
	Kill(context.Context, string, containerexec.Ownership) error
	RemoveStopped(context.Context, string, containerexec.Ownership) error
	Stats(context.Context, string, containerexec.Ownership) (containerexec.Stats, error)
}

func (s *Supervisor) ensureContainerStopped(serverID string) error {
	record, err := s.Store.GetContainerExecution(serverID)
	if err != nil || record == nil {
		return err
	}
	if record.ContainerID == "" {
		if record.State == "installed" {
			return nil
		}
		return fmt.Errorf("%w: server %s has an incomplete container operation", containerexec.ErrReconciliationRequired, serverID)
	}
	if record.State == "installing" || record.State == "install-failed" || record.State == "reconciliation-required" {
		return fmt.Errorf("%w: server %s has an incomplete container operation", containerexec.ErrReconciliationRequired, serverID)
	}
	runtime := s.containerEngine
	if runtime == nil {
		engine, err := containerexec.NewEngine()
		if err != nil {
			return err
		}
		runtime = engine
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	owner := containerexec.Ownership{ServerID: serverID, ExecutionID: record.ExecutionID, ImageDigest: record.ImageDigest}
	info, err := runtime.InspectOwned(ctx, record.ContainerID, owner)
	if err != nil {
		return fmt.Errorf("verify container is stopped before data operation: %w", err)
	}
	if info.Running {
		return fmt.Errorf("server must be STOPPED with no live container")
	}
	return nil
}

// PrepareContainerForRestore retires only the journal-owned container and
// keeps a portable installed-image pin; Podman never deletes the bind mount.
func (s *Supervisor) PrepareContainerForRestore(ctx context.Context, serverID, backend, imageDigest string) error {
	record, err := s.Store.GetContainerExecution(serverID)
	if err != nil || record == nil {
		return err
	}
	if backend != "podman-rootless" || !containerexec.ValidImageDigest(imageDigest) {
		return errors.New("container restore metadata is missing a compatible backend or image digest")
	}
	if record.ContainerID != "" {
		if err := s.ensureContainerStopped(serverID); err != nil {
			return err
		}
		opCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		defer cancel()
		runtime := s.containerEngine
		if runtime == nil {
			engine, err := containerexec.NewEngine()
			if err != nil {
				return err
			}
			runtime = engine
		}
		owner := containerexec.Ownership{ServerID: serverID, ExecutionID: record.ExecutionID, ImageDigest: record.ImageDigest}
		if err := runtime.RemoveStopped(opCtx, record.ContainerID, owner); err != nil {
			return err
		}
	} else if record.State != "installed" {
		return fmt.Errorf("%w: container identity is incomplete before restore", containerexec.ErrReconciliationRequired)
	}
	record.ContainerID = ""
	record.State = "installed"
	record.InstallStage = ""
	record.InstallDigest = ""
	if err := s.Store.SaveContainerExecution(*record); err != nil {
		return fmt.Errorf("container was removed but its journal could not be updated: %w", err)
	}
	return nil
}

type containerSession struct {
	runtime containerRuntime
	owner   containerexec.Ownership
	record  storage.ContainerExecutionRecord
}

func (s *Supervisor) prepareContainer(srv *domain.Server, plan sdk.ContainerPlan) (*exec.Cmd, *containerSession, error) {
	runtime := s.containerEngine
	if runtime == nil {
		engine, err := containerexec.NewEngine()
		if err != nil {
			return nil, nil, err
		}
		runtime = engine
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	if _, err := runtime.Capabilities(ctx); err != nil {
		return nil, nil, err
	}

	record, err := s.Store.GetContainerExecution(srv.ID)
	if err != nil {
		return nil, nil, fmt.Errorf("load container execution journal: %w", err)
	}
	fresh := record == nil
	if record == nil {
		found, exists, err := runtime.FindServer(ctx, srv.ID)
		if err != nil {
			return nil, nil, err
		}
		if exists {
			return nil, nil, fmt.Errorf("%w: server %s already has labeled container %s without a journal", containerexec.ErrReconciliationRequired, srv.ID, found.ID)
		}
		state := "creating"
		if plan.Installer != nil {
			state = "installing"
		}
		record = &storage.ContainerExecutionRecord{ServerID: srv.ID, ExecutionID: uuid.NewString(), ImageDigest: plan.ImageDigest, State: state}
		if plan.Installer != nil {
			stageName := ".navi-install-" + record.ExecutionID
			if _, _, _, err := s.installPaths(srv, stageName, true); err != nil {
				return nil, nil, err
			}
		}
		if err := s.Store.SaveContainerExecution(*record); err != nil {
			return nil, nil, fmt.Errorf("journal container creation: %w", err)
		}
	} else if record.ImageDigest != plan.ImageDigest {
		return nil, nil, fmt.Errorf("%w: stopped container image change requires the controlled update flow", containerexec.ErrReconciliationRequired)
	}
	owner := containerexec.Ownership{ServerID: record.ServerID, ExecutionID: record.ExecutionID, ImageDigest: record.ImageDigest}
	if plan.Installer != nil {
		if fresh {
			if err := s.runStagedInstaller(ctx, runtime, owner, srv, plan, record); err != nil {
				return nil, nil, err
			}
		} else if record.State == "install-ready" {
			if err := s.promoteContainerInstall(srv, record); err != nil {
				return nil, nil, err
			}
		} else if record.State == "installing" || record.State == "install-failed" {
			return nil, nil, fmt.Errorf("%w: interrupted container installation is preserved for manual recovery", containerexec.ErrReconciliationRequired)
		} else if record.State == "creating" && record.ContainerID == "" {
			return nil, nil, fmt.Errorf("%w: installer state is not journaled", containerexec.ErrReconciliationRequired)
		}
	} else if record.State == "installing" || record.State == "install-failed" || record.State == "install-ready" {
		return nil, nil, fmt.Errorf("%w: container installation requires its pinned installer plan", containerexec.ErrReconciliationRequired)
	}
	info, found, err := runtime.FindOwned(ctx, owner)
	if err != nil {
		return nil, nil, err
	}
	if found {
		if record.ContainerID != "" && record.ContainerID != info.ID {
			return nil, nil, fmt.Errorf("%w: journal and execution label identify different container IDs", containerexec.ErrOwnershipConflict)
		}
		record.ContainerID = info.ID
		if info.Running {
			record.State = "running"
		} else {
			record.State = "created"
		}
		if err := s.Store.SaveContainerExecution(*record); err != nil {
			return nil, nil, fmt.Errorf("persist reconciled container identity: %w", err)
		}
	} else {
		if (record.State != "creating" && record.State != "installed") || record.ContainerID != "" {
			return nil, nil, fmt.Errorf("%w: journaled container %s is missing", containerexec.ErrReconciliationRequired, record.ContainerID)
		}
		folderName := srv.FolderName
		if folderName == "" {
			folderName = srv.ID
		}
		id, err := runtime.Create(ctx, owner, plan, s.ServersPath, folderName)
		if err != nil {
			return nil, nil, err
		}
		record.ContainerID = id
		record.State = "created"
		if err := s.Store.SaveContainerExecution(*record); err != nil {
			return nil, nil, fmt.Errorf("%w: container %s was created but its identity could not be journaled: %v", containerexec.ErrReconciliationRequired, id, err)
		}
	}

	command, err := runtime.AttachCommand(context.Background(), record.ContainerID, owner, !info.Running)
	if err != nil {
		return nil, nil, err
	}
	record.State = "starting"
	if err := s.Store.SaveContainerExecution(*record); err != nil {
		return nil, nil, fmt.Errorf("journal container start: %w", err)
	}
	return command, &containerSession{runtime: runtime, owner: owner, record: *record}, nil
}

func (s *Supervisor) ValidateContainerRuntime(ctx context.Context, srv *domain.Server, imageDigest string) error {
	if s.Plugins == nil || srv == nil || srv.PluginID == "" {
		return errors.New("container restore provider is unavailable")
	}
	directory := s.Context(srv).Directory
	var plan sdk.ExecutionPlan
	if srv.PluginID == gamerecipes.ProviderID {
		resolved, _, err := s.recipePlan(srv, directory)
		if err != nil {
			return err
		}
		plan = resolved
	} else {
		host, err := s.Plugins.Get(srv.PluginID)
		if err != nil {
			return err
		}
		if err := host.Call(ctx, "execution.plan", s.Context(srv), &plan); err != nil {
			return err
		}
	}
	if err := containerexec.ValidatePlan(plan); err != nil {
		return fmt.Errorf("restored container plan is invalid: %w", err)
	}
	if plan.Container == nil || plan.Container.ImageDigest != imageDigest {
		return errors.New("restored server resolves to a different container image digest")
	}
	return nil
}

func (s *Supervisor) stopContainerAfterAttach(session *containerSession, waitErr error) {
	if session == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	info, err := session.runtime.InspectOwned(ctx, session.record.ContainerID, session.owner)
	if err == nil && info.Running {
		if waitErr == nil {
			waitErr = errors.New("container attach ended while the game container was still running")
		}
		if killErr := session.runtime.Kill(ctx, session.record.ContainerID, session.owner); killErr != nil {
			err = errors.Join(err, killErr)
		} else {
			info, err = session.runtime.InspectOwned(ctx, session.record.ContainerID, session.owner)
		}
	}
	if err != nil || info.Running {
		session.record.State = "reconciliation-required"
		slog.Warn("container state requires reconciliation after console attach ended", "server", session.owner.ServerID, "error", errors.Join(err, waitErr))
	} else {
		session.record.State = "stopped"
	}
	if saveErr := s.Store.SaveContainerExecution(session.record); saveErr != nil {
		slog.Warn("could not persist container state after console attach ended", "server", session.owner.ServerID, "error", saveErr)
	}
}
