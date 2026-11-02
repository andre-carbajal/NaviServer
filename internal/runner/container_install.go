package runner

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	sdk "github.com/andre-carbajal/NaviServer/plugin-sdk"
	"naviserver/internal/containerexec"
	"naviserver/internal/domain"
	"naviserver/internal/storage"
)

const maxInstallerEntries = 100000

func (s *Supervisor) runStagedInstaller(ctx context.Context, runtime containerRuntime, owner containerexec.Ownership, srv *domain.Server, plan sdk.ContainerPlan, record *storage.ContainerExecutionRecord) error {
	stageName := ".navi-install-" + record.ExecutionID
	stagePath, targetPath, targetMode, err := s.installPaths(srv, stageName, true)
	if err != nil {
		return err
	}
	record.InstallStage = stageName
	if err := s.Store.SaveContainerExecution(*record); err != nil {
		return fmt.Errorf("journal installer staging directory: %w", err)
	}
	if err := os.Mkdir(stagePath, 0700); err != nil {
		return fmt.Errorf("create installer staging directory: %w", err)
	}
	// shortcut: installer disk writes are unbounded; require an enforceable filesystem quota before multi-tenant host support.
	if _, err := runtime.Install(ctx, owner, plan, stagePath); err != nil {
		record.State = "install-failed"
		if saveErr := s.Store.SaveContainerExecution(*record); saveErr != nil {
			err = errors.Join(err, fmt.Errorf("persist failed installer state: %w", saveErr))
		}
		return err
	}
	digest, err := stagedTreeDigest(stagePath)
	if err != nil {
		record.State = "install-failed"
		_ = s.Store.SaveContainerExecution(*record)
		return fmt.Errorf("validate installer output: %w", err)
	}
	record.InstallDigest = digest
	record.State = "install-ready"
	if err := s.Store.SaveContainerExecution(*record); err != nil {
		return fmt.Errorf("journal validated installer output: %w", err)
	}
	return s.promoteContainerInstallWithPaths(targetPath, stagePath, targetMode, record)
}

func (s *Supervisor) promoteContainerInstall(srv *domain.Server, record *storage.ContainerExecutionRecord) error {
	if record.InstallStage != ".navi-install-"+record.ExecutionID || !containerexec.ValidImageDigest(record.InstallDigest) {
		return fmt.Errorf("%w: installer staging identity or digest is invalid", containerexec.ErrReconciliationRequired)
	}
	stagePath, targetPath, targetMode, err := s.installPaths(srv, record.InstallStage, false)
	if err != nil {
		return err
	}
	return s.promoteContainerInstallWithPaths(targetPath, stagePath, targetMode, record)
}

func (s *Supervisor) promoteContainerInstallWithPaths(targetPath, stagePath string, targetMode os.FileMode, record *storage.ContainerExecutionRecord) error {
	stageInfo, stageErr := os.Lstat(stagePath)
	if os.IsNotExist(stageErr) {
		digest, err := stagedTreeDigest(targetPath)
		if err != nil || digest != record.InstallDigest {
			return fmt.Errorf("%w: staged output is missing and target does not match the install journal", containerexec.ErrReconciliationRequired)
		}
	} else if stageErr != nil || !stageInfo.IsDir() || stageInfo.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%w: installer stage is not a regular managed directory", containerexec.ErrReconciliationRequired)
	} else {
		digest, err := stagedTreeDigest(stagePath)
		if err != nil || digest != record.InstallDigest {
			return fmt.Errorf("%w: installer stage changed after validation", containerexec.ErrReconciliationRequired)
		}
		entries, err := os.ReadDir(targetPath)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		if len(entries) > 0 {
			return errors.New("installer target is no longer empty; staged data was preserved")
		}
		if err := os.Remove(targetPath); err != nil && !os.IsNotExist(err) {
			return err
		}
		if err := os.Rename(stagePath, targetPath); err != nil {
			_ = os.Mkdir(targetPath, targetMode.Perm())
			return fmt.Errorf("publish staged installation: %w", err)
		}
		if err := os.Chmod(targetPath, targetMode.Perm()); err != nil {
			_ = os.Rename(targetPath, stagePath)
			_ = os.Mkdir(targetPath, targetMode.Perm())
			return fmt.Errorf("restore instance directory permissions: %w", err)
		}
	}
	record.State = "installed"
	record.InstallStage = ""
	record.InstallDigest = ""
	if err := s.Store.SaveContainerExecution(*record); err != nil {
		return fmt.Errorf("installation was published but its journal needs reconciliation: %w", err)
	}
	return nil
}

func (s *Supervisor) installPaths(srv *domain.Server, stageName string, requireEmptyTarget bool) (string, string, os.FileMode, error) {
	if stageName == "" || filepath.Base(stageName) != stageName || !strings.HasPrefix(stageName, ".navi-install-") || strings.ContainsAny(stageName, "/\\:\x00") {
		return "", "", 0, errors.New("invalid installer staging identity")
	}
	folderName := srv.FolderName
	if folderName == "" {
		folderName = srv.ID
	}
	if folderName == "" || filepath.Base(folderName) != folderName || strings.ContainsAny(folderName, "/\\:\x00") {
		return "", "", 0, errors.New("invalid server directory for installer")
	}
	root, err := filepath.Abs(s.ServersPath)
	if err != nil {
		return "", "", 0, err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return "", "", 0, errors.New("managed servers directory is unavailable")
	}
	stagePath := filepath.Join(root, stageName)
	targetPath := filepath.Join(root, folderName)
	targetInfo, err := os.Lstat(targetPath)
	if os.IsNotExist(err) && !requireEmptyTarget {
		targetInfo = nil
	} else if err != nil || !targetInfo.IsDir() || targetInfo.Mode()&os.ModeSymlink != 0 {
		return "", "", 0, errors.New("installer target must be an existing managed directory")
	}
	if targetInfo != nil {
		realTarget, err := filepath.EvalSymlinks(targetPath)
		if err != nil || realTarget != targetPath {
			return "", "", 0, errors.New("installer target cannot resolve through symlinks")
		}
	}
	if requireEmptyTarget {
		entries, err := os.ReadDir(targetPath)
		if err != nil {
			return "", "", 0, err
		}
		if len(entries) != 0 {
			return "", "", 0, errors.New("container installer only runs against a fresh empty server directory")
		}
		if _, err := os.Lstat(stagePath); err == nil {
			return "", "", 0, fmt.Errorf("installer staging directory already exists: %s", stageName)
		} else if !os.IsNotExist(err) {
			return "", "", 0, err
		}
	}
	targetMode := os.FileMode(0755)
	if targetInfo != nil {
		targetMode = targetInfo.Mode().Perm()
	}
	return stagePath, targetPath, targetMode, nil
}

func stagedTreeDigest(root string) (string, error) {
	info, err := os.Lstat(root)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("staged output root must be an existing non-symlink directory")
	}
	hash := sha256.New()
	count := 0
	err = filepath.WalkDir(root, func(name string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if name == root {
			return nil
		}
		count++
		if count > maxInstallerEntries {
			return errors.New("installer output contains too many filesystem entries")
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return errors.New("installer output may not contain symbolic links")
		}
		fileInfo, err := entry.Info()
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(root, name)
		if err != nil {
			return err
		}
		if !fileInfo.IsDir() && !fileInfo.Mode().IsRegular() {
			return errors.New("installer output contains a non-regular file")
		}
		_, _ = fmt.Fprintf(hash, "%s\x00%d\x00%d\x00", filepath.ToSlash(relative), fileInfo.Mode().Perm(), fileInfo.Size())
		if fileInfo.IsDir() {
			return nil
		}
		file, err := os.Open(name)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(hash, file)
		return errors.Join(copyErr, file.Close())
	})
	if err != nil {
		return "", err
	}
	return "sha256:" + hex.EncodeToString(hash.Sum(nil)), nil
}
