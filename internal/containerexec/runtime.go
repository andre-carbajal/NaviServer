package containerexec

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"

	sdk "github.com/andre-carbajal/NaviServer/plugin-sdk"
)

const (
	managedLabel      = "io.naviserver.managed"
	serverLabel       = "io.naviserver.server-id"
	executionLabel    = "io.naviserver.execution-id"
	digestLabel       = "io.naviserver.image-digest"
	managedLabelValue = "true"
)

var (
	identityValue = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)
	containerID   = regexp.MustCompile(`^[a-f0-9]{12,64}$`)
)

var (
	ErrOwnershipConflict      = errors.New("container ownership conflict")
	ErrReconciliationRequired = errors.New("container execution requires reconciliation")
)

type Engine struct {
	Binary string
	run    commandRunner
}

type Ownership struct {
	ServerID    string
	ExecutionID string
	ImageDigest string
}

type ContainerInfo struct {
	ID      string
	Running bool
	Status  string
	Labels  map[string]string
}

type inspectDocument struct {
	ID     string `json:"Id"`
	Config struct {
		Labels map[string]string `json:"Labels"`
	} `json:"Config"`
	State struct {
		Running bool   `json:"Running"`
		Status  string `json:"Status"`
	} `json:"State"`
}

func NewEngine() (*Engine, error) {
	binary, err := exec.LookPath("podman")
	if err != nil {
		return nil, fmt.Errorf("%w: Podman executable was not found", ErrExecutorUnavailable)
	}
	return &Engine{Binary: binary, run: runCommand}, nil
}

func (e *Engine) Capabilities(ctx context.Context) (Capabilities, error) {
	if e == nil || e.run == nil || e.Binary == "" {
		return Capabilities{}, fmt.Errorf("%w: Podman engine is not configured", ErrUnsupported)
	}
	return probe(ctx, runtime.GOOS, runtime.GOARCH, e.Binary, e.run)
}

func (e *Engine) Create(ctx context.Context, owner Ownership, plan sdk.ContainerPlan, serversRoot, folderName string) (string, error) {
	if err := validateOwnership(owner); err != nil {
		return "", err
	}
	if err := ValidateContainerPlan(&plan); err != nil {
		return "", err
	}
	if owner.ImageDigest != plan.ImageDigest {
		return "", errors.New("container image digest does not match its ownership record")
	}
	caps, err := e.Capabilities(ctx)
	if err != nil {
		return "", err
	}
	if !caps.Rootless || caps.OS != "linux" || caps.Arch != "amd64" {
		return "", fmt.Errorf("%w: verified runtime is outside the approved tuple", ErrUnsupported)
	}
	dataPath, err := managedInstancePath(serversRoot, folderName)
	if err != nil {
		return "", err
	}
	args, err := createArgs(owner, plan, dataPath)
	if err != nil {
		return "", err
	}
	image := plan.Image + "@" + plan.ImageDigest
	if _, err := e.call(ctx, "pull", "--quiet", image); err != nil {
		return "", fmt.Errorf("pull pinned container image: %w", err)
	}
	output, err := e.call(ctx, args...)
	if err != nil {
		return "", fmt.Errorf("create owned container: %w", err)
	}
	id := strings.TrimSpace(string(output))
	if !containerID.MatchString(id) {
		return "", fmt.Errorf("%w: Podman returned an invalid container ID", ErrReconciliationRequired)
	}
	return id, nil
}

func createArgs(owner Ownership, plan sdk.ContainerPlan, dataPath string) ([]string, error) {
	if err := validateOwnership(owner); err != nil {
		return nil, err
	}
	if err := ValidateContainerPlan(&plan); err != nil {
		return nil, err
	}
	if owner.ImageDigest != plan.ImageDigest {
		return nil, errors.New("container image digest does not match its ownership record")
	}
	if strings.ContainsAny(dataPath, ":,\x00") {
		return nil, errors.New("managed data path contains a Podman volume delimiter")
	}
	args := []string{
		"create", "--quiet",
		"--name", "navi-" + owner.ExecutionID,
		"--label", managedLabel + "=" + managedLabelValue,
		"--label", serverLabel + "=" + owner.ServerID,
		"--label", executionLabel + "=" + owner.ExecutionID,
		"--label", digestLabel + "=" + owner.ImageDigest,
		"--network=bridge",
		"--userns=keep-id:uid=" + strconv.FormatUint(uint64(plan.UID), 10) + ",gid=" + strconv.FormatUint(uint64(plan.GID), 10),
		"--user", strconv.FormatUint(uint64(plan.UID), 10) + ":" + strconv.FormatUint(uint64(plan.GID), 10),
		"--cap-drop=all",
		"--security-opt=no-new-privileges",
		"--read-only",
		"--tmpfs=/tmp:rw,noexec,nosuid,size=64m",
		"--workdir", plan.DataMount,
		"--volume", dataPath + ":" + plan.DataMount + ":Z,rw",
		"--cpus", strconv.FormatFloat(plan.Limits.CPUCores, 'f', -1, 64),
		"--memory", strconv.FormatUint(plan.Limits.MemoryBytes, 10),
		"--pids-limit", strconv.FormatUint(uint64(plan.Limits.PIDs), 10),
		"--pull=never",
		"--interactive",
	}
	for _, endpoint := range plan.Endpoints {
		// shortcut: retain wildcard binding; keep LAN/VPN-only support gated until an administrator-scoped binding policy is approved.
		args = append(args, "--publish", fmt.Sprintf("%d:%d/%s", endpoint.HostPort, endpoint.ContainerPort, endpoint.Protocol))
	}
	for _, key := range sortedEnvKeys(plan.Runtime.Env) {
		args = append(args, "--env", key+"="+plan.Runtime.Env[key])
	}
	args = append(args, plan.Image+"@"+plan.ImageDigest)
	args = append(args, plan.Runtime.Command...)
	return args, nil
}

func (e *Engine) Install(ctx context.Context, owner Ownership, plan sdk.ContainerPlan, stagePath string) ([]byte, error) {
	if err := validateOwnership(owner); err != nil {
		return nil, err
	}
	if err := ValidateContainerPlan(&plan); err != nil {
		return nil, err
	}
	if plan.Installer == nil || owner.ImageDigest != plan.ImageDigest {
		return nil, errors.New("container installer and matching immutable image are required")
	}
	info, err := os.Lstat(stagePath)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 || !filepath.IsAbs(stagePath) || strings.ContainsAny(stagePath, ":,\x00") {
		return nil, errors.New("installer staging path must be an existing absolute directory without volume delimiters")
	}
	if _, err := e.Capabilities(ctx); err != nil {
		return nil, err
	}
	if _, err := e.call(ctx, "pull", "--quiet", plan.Image+"@"+plan.ImageDigest); err != nil {
		return nil, fmt.Errorf("pull pinned installer image: %w", err)
	}
	args := []string{
		"run", "--rm", "--name", "navi-" + owner.ExecutionID + "-installer",
		"--label", managedLabel + "=" + managedLabelValue,
		"--label", serverLabel + "=" + owner.ServerID,
		"--label", executionLabel + "=" + owner.ExecutionID,
		"--label", digestLabel + "=" + owner.ImageDigest,
		"--network=bridge",
		"--userns=keep-id:uid=" + strconv.FormatUint(uint64(plan.UID), 10) + ",gid=" + strconv.FormatUint(uint64(plan.GID), 10),
		"--user", strconv.FormatUint(uint64(plan.UID), 10) + ":" + strconv.FormatUint(uint64(plan.GID), 10),
		"--cap-drop=all", "--security-opt=no-new-privileges", "--read-only",
		"--tmpfs=/tmp:rw,noexec,nosuid,size=64m", "--workdir", plan.DataMount,
		"--volume", stagePath + ":" + plan.DataMount + ":Z,rw",
		"--cpus", strconv.FormatFloat(plan.Limits.CPUCores, 'f', -1, 64),
		"--memory", strconv.FormatUint(plan.Limits.MemoryBytes, 10),
		"--pids-limit", strconv.FormatUint(uint64(plan.Limits.PIDs), 10), "--pull=never",
	}
	for _, key := range sortedEnvKeys(plan.Installer.Env) {
		args = append(args, "--env", key+"="+plan.Installer.Env[key])
	}
	args = append(args, plan.Image+"@"+plan.ImageDigest)
	args = append(args, plan.Installer.Command...)
	output, err := e.call(ctx, args...)
	if err != nil {
		return output, fmt.Errorf("run staged container installer: %w", err)
	}
	return output, nil
}

func sortedEnvKeys(environment map[string]string) []string {
	keys := make([]string, 0, len(environment))
	for key := range environment {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func (e *Engine) AttachCommand(ctx context.Context, id string, owner Ownership, start bool) (*exec.Cmd, error) {
	if _, err := e.InspectOwned(ctx, id, owner); err != nil {
		return nil, err
	}
	args := []string{"--remote=false"}
	if start {
		args = append(args, "start", "--attach", "--interactive", id)
	} else {
		args = append(args, "attach", "--interactive", id)
	}
	command := exec.CommandContext(ctx, e.Binary, args...)
	command.Env = localPodmanEnvironment(os.Environ())
	return command, nil
}

func (e *Engine) Inspect(ctx context.Context, id string) (ContainerInfo, error) {
	if err := e.validateID(id); err != nil {
		return ContainerInfo{}, err
	}
	output, err := e.call(ctx, "container", "inspect", id)
	if err != nil {
		return ContainerInfo{}, fmt.Errorf("inspect container: %w", err)
	}
	var documents []inspectDocument
	if err := json.Unmarshal(output, &documents); err == nil && len(documents) == 1 {
		return containerInfo(documents[0]), nil
	}
	var document inspectDocument
	if err := json.Unmarshal(output, &document); err != nil || document.ID == "" {
		return ContainerInfo{}, fmt.Errorf("%w: invalid Podman inspection metadata", ErrReconciliationRequired)
	}
	return containerInfo(document), nil
}

func (e *Engine) FindOwned(ctx context.Context, owner Ownership) (ContainerInfo, bool, error) {
	if err := validateOwnership(owner); err != nil {
		return ContainerInfo{}, false, err
	}
	return e.findByLabels(ctx, owner.ServerID, executionLabel, owner.ExecutionID, func(info ContainerInfo) error {
		return verifyOwnership(info, owner)
	})
}

// FindServer detects unjournaled containers so a missing database record never
// causes a second runtime to be launched for the same server.
func (e *Engine) FindServer(ctx context.Context, serverID string) (ContainerInfo, bool, error) {
	if !identityValue.MatchString(serverID) {
		return ContainerInfo{}, false, errors.New("invalid server identity")
	}
	return e.findByLabels(ctx, serverID, serverLabel, serverID, func(info ContainerInfo) error {
		if info.Labels[managedLabel] != managedLabelValue || info.Labels[serverLabel] != serverID {
			return fmt.Errorf("%w: server labels do not match", ErrOwnershipConflict)
		}
		return nil
	})
}

// FindServerExecution recognizes only a managed server container whose full
// ownership labels match a durable node-side execution record.
func (e *Engine) FindServerExecution(ctx context.Context, serverID string, owners []Ownership) (ContainerInfo, Ownership, bool, error) {
	info, found, err := e.FindServer(ctx, serverID)
	if err != nil || !found {
		return info, Ownership{}, found, err
	}
	for _, owner := range owners {
		if owner.ServerID == serverID && verifyOwnership(info, owner) == nil {
			return info, owner, true, nil
		}
	}
	return ContainerInfo{}, Ownership{}, false, fmt.Errorf("%w: managed container has no matching durable execution record", ErrReconciliationRequired)
}

func (e *Engine) findByLabels(ctx context.Context, serverID, label, value string, verify func(ContainerInfo) error) (ContainerInfo, bool, error) {
	output, err := e.call(ctx, "ps", "--all", "--quiet", "--no-trunc", "--filter", "label="+managedLabel+"="+managedLabelValue, "--filter", "label="+label+"="+value)
	if err != nil {
		return ContainerInfo{}, false, fmt.Errorf("discover labeled container: %w", err)
	}
	ids := strings.Fields(string(output))
	if len(ids) == 0 {
		return ContainerInfo{}, false, nil
	}
	if len(ids) != 1 {
		return ContainerInfo{}, false, fmt.Errorf("%w: multiple containers carry one execution identity", ErrOwnershipConflict)
	}
	info, err := e.Inspect(ctx, ids[0])
	if err != nil {
		return ContainerInfo{}, false, err
	}
	if err := verify(info); err != nil {
		return ContainerInfo{}, false, err
	}
	if info.Labels[serverLabel] != serverID {
		return ContainerInfo{}, false, fmt.Errorf("%w: container belongs to a different server", ErrOwnershipConflict)
	}
	return info, true, nil
}

func (e *Engine) InspectOwned(ctx context.Context, id string, owner Ownership) (ContainerInfo, error) {
	if err := validateOwnership(owner); err != nil {
		return ContainerInfo{}, err
	}
	info, err := e.Inspect(ctx, id)
	if err != nil {
		return ContainerInfo{}, err
	}
	if err := verifyOwnership(info, owner); err != nil {
		return ContainerInfo{}, err
	}
	return info, nil
}

func (e *Engine) Stop(ctx context.Context, id string, owner Ownership, timeoutSeconds int) error {
	info, err := e.InspectOwned(ctx, id, owner)
	if err != nil || !info.Running {
		return err
	}
	if timeoutSeconds < 1 || timeoutSeconds > 300 {
		return errors.New("container stop timeout must be between 1 and 300 seconds")
	}
	if _, err := e.call(ctx, "stop", "--time", strconv.Itoa(timeoutSeconds), id); err != nil {
		return fmt.Errorf("stop owned container: %w", err)
	}
	return nil
}

// Start starts only a stopped container whose complete ownership labels match.
func (e *Engine) Start(ctx context.Context, id string, owner Ownership) error {
	info, err := e.InspectOwned(ctx, id, owner)
	if err != nil || info.Running {
		return err
	}
	if _, err := e.call(ctx, "start", id); err != nil {
		return fmt.Errorf("start owned container: %w", err)
	}
	return nil
}

func (e *Engine) Kill(ctx context.Context, id string, owner Ownership) error {
	info, err := e.InspectOwned(ctx, id, owner)
	if err != nil || !info.Running {
		return err
	}
	if _, err := e.call(ctx, "kill", "--signal", "KILL", id); err != nil {
		return fmt.Errorf("kill owned container: %w", err)
	}
	return nil
}

func (e *Engine) RemoveStopped(ctx context.Context, id string, owner Ownership) error {
	info, err := e.InspectOwned(ctx, id, owner)
	if err != nil {
		return err
	}
	if info.Running {
		return errors.New("cannot remove a running game container")
	}
	if _, err := e.call(ctx, "rm", id); err != nil {
		return fmt.Errorf("remove stopped container without deleting data: %w", err)
	}
	return nil
}

func (e *Engine) call(ctx context.Context, args ...string) ([]byte, error) {
	if e == nil || e.run == nil || e.Binary == "" {
		return nil, fmt.Errorf("%w: Podman engine is not configured", ErrUnsupported)
	}
	localArgs := append([]string{"--remote=false"}, args...)
	return e.run(ctx, e.Binary, localArgs...)
}

func (e *Engine) validateID(id string) error {
	if e == nil || e.Binary == "" || e.run == nil {
		return fmt.Errorf("%w: Podman engine is not configured", ErrUnsupported)
	}
	if !containerID.MatchString(id) {
		return errors.New("invalid container ID")
	}
	return nil
}

func validateOwnership(owner Ownership) error {
	if !identityValue.MatchString(owner.ServerID) || !identityValue.MatchString(owner.ExecutionID) || !imageDigest.MatchString(owner.ImageDigest) {
		return errors.New("invalid container ownership identity")
	}
	return nil
}

func verifyOwnership(info ContainerInfo, owner Ownership) error {
	labels := info.Labels
	if labels[managedLabel] != managedLabelValue || labels[serverLabel] != owner.ServerID || labels[executionLabel] != owner.ExecutionID || labels[digestLabel] != owner.ImageDigest {
		return fmt.Errorf("%w: container labels do not match the requested server execution", ErrOwnershipConflict)
	}
	return nil
}

func containerInfo(document inspectDocument) ContainerInfo {
	return ContainerInfo{ID: document.ID, Running: document.State.Running, Status: document.State.Status, Labels: document.Config.Labels}
}

func managedInstancePath(serversRoot, folderName string) (string, error) {
	if folderName == "" || folderName == "." || folderName == ".." || filepath.Base(folderName) != folderName || strings.ContainsAny(folderName, `/\`) {
		return "", errors.New("invalid managed instance directory")
	}
	root, err := filepath.Abs(serversRoot)
	if err != nil {
		return "", err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return "", errors.New("managed servers directory is unavailable")
	}
	instance := filepath.Join(root, folderName)
	info, err := os.Lstat(instance)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("managed instance directory must be an existing non-symlink directory")
	}
	real, err := filepath.EvalSymlinks(instance)
	if err != nil || real != instance {
		return "", errors.New("managed instance directory must not resolve through symlinks")
	}
	relative, err := filepath.Rel(root, real)
	if err != nil || relative == "." || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) || filepath.IsAbs(relative) {
		return "", errors.New("managed instance directory escapes the server root")
	}
	return real, nil
}
