package containerexec

import (
	"errors"
	"math"
	"path"
	"regexp"
	"strconv"
	"strings"

	sdk "github.com/andre-carbajal/NaviServer/plugin-sdk"
)

const (
	dataMountPath      = "/srv"
	maxCommandArgs     = 128
	maxArgumentBytes   = 8192
	maxEnvironmentVars = 128
	maxEndpointCount   = 32
)

var (
	imageRepository = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9.-]*[a-z0-9])?(?::[0-9]{1,5})?/[a-z0-9]+(?:[._/-][a-z0-9]+)*$`)
	imageDigest     = regexp.MustCompile(`^sha256:[a-f0-9]{64}$`)
	envKey          = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	endpointID      = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
)

// ValidatePlan rejects conflicting native fields and unsafe container options
// before the core constructs any Podman command.
func ValidatePlan(plan sdk.ExecutionPlan) error {
	if plan.Container == nil {
		return nil
	}
	if plan.Executable != "" || plan.Directory != "" || len(plan.Args) != 0 || len(plan.Env) != 0 || len(plan.Endpoints) != 0 || len(plan.Preparation) != 0 {
		return errors.New("container execution cannot include native host execution fields")
	}
	if strings.TrimSpace(plan.Stop.Command) == "" || strings.ContainsAny(plan.Stop.Command, "\r\n\x00") || plan.Stop.TimeoutSeconds < 1 || plan.Stop.TimeoutSeconds > 300 {
		return errors.New("container stop policy requires a single-line command and timeout from 1 to 300 seconds")
	}
	if len(plan.ReadyPattern) == 0 || len(plan.ReadyPattern) > 256 {
		return errors.New("container execution requires a bounded readiness pattern")
	}
	if _, err := regexp.Compile(plan.ReadyPattern); err != nil {
		return errors.New("container readiness pattern is invalid")
	}
	return ValidateContainerPlan(plan.Container)
}

func ValidateContainerPlan(container *sdk.ContainerPlan) error {
	if container == nil {
		return errors.New("container execution plan is required")
	}
	if !validImageRepository(container.Image) || !imageDigest.MatchString(container.ImageDigest) {
		return errors.New("container image must be a qualified immutable SHA-256 reference")
	}
	if container.DataMount != dataMountPath {
		return errors.New("container data mount must use the core-managed /srv path")
	}
	if container.UID == 0 || container.GID == 0 {
		return errors.New("container execution requires non-root UID and GID")
	}
	if err := validateContainerCommand(container.Runtime); err != nil {
		return errors.New("invalid container runtime command: " + err.Error())
	}
	if container.Installer != nil {
		if err := validateContainerCommand(*container.Installer); err != nil {
			return errors.New("invalid container installer command: " + err.Error())
		}
	}
	if container.Limits.CPUCores <= 0 || math.IsNaN(container.Limits.CPUCores) || math.IsInf(container.Limits.CPUCores, 0) || container.Limits.CPUCores > 1024 {
		return errors.New("container CPU limit must be finite and between 0 and 1024 cores")
	}
	if container.Limits.MemoryBytes == 0 || container.Limits.MemoryBytes > math.MaxInt64 {
		return errors.New("container memory limit must fit a positive signed 64-bit byte count")
	}
	if container.Limits.PIDs == 0 || container.Limits.PIDs > math.MaxInt32 {
		return errors.New("container PID limit must be between 1 and 2147483647")
	}
	if len(container.Endpoints) == 0 || len(container.Endpoints) > maxEndpointCount {
		return errors.New("container execution must declare between 1 and 32 endpoint mappings")
	}
	seenNames := make(map[string]bool, len(container.Endpoints))
	seenPorts := make(map[string]bool, len(container.Endpoints))
	for _, endpoint := range container.Endpoints {
		if !endpointID.MatchString(endpoint.Name) || seenNames[endpoint.Name] || (endpoint.Protocol != "tcp" && endpoint.Protocol != "udp") || endpoint.HostPort < 1 || endpoint.HostPort > 65535 || endpoint.ContainerPort < 1 || endpoint.ContainerPort > 65535 {
			return errors.New("invalid or duplicate container endpoint mapping")
		}
		seenNames[endpoint.Name] = true
		portKey := endpoint.Protocol + "/" + strconv.Itoa(endpoint.HostPort)
		// A TCP and UDP mapping may share the same number, but two mappings for
		// one host protocol/port cannot be published by the same executor.
		if seenPorts[portKey] {
			return errors.New("container endpoint mappings contain a duplicate host port")
		}
		seenPorts[portKey] = true
	}
	return nil
}

func ValidImageDigest(digest string) bool {
	return imageDigest.MatchString(digest)
}

func validImageRepository(image string) bool {
	if !imageRepository.MatchString(image) || strings.Contains(image, "..") {
		return false
	}
	registry := strings.SplitN(image, "/", 2)[0]
	if index := strings.LastIndexByte(registry, ':'); index >= 0 {
		port, err := strconv.Atoi(registry[index+1:])
		if err != nil || port < 1 || port > 65535 {
			return false
		}
	}
	return true
}

func validateContainerCommand(command sdk.ContainerCommand) error {
	if len(command.Command) == 0 || len(command.Command) > maxCommandArgs {
		return errors.New("argv must contain between 1 and 128 items")
	}
	executable := command.Command[0]
	if !path.IsAbs(executable) || executable == "/" || path.Clean(executable) != executable || strings.Contains(executable, "\\") {
		return errors.New("executable must be a clean absolute POSIX path inside the image")
	}
	totalBytes := 0
	for _, arg := range command.Command {
		if len(arg) > maxArgumentBytes || strings.ContainsRune(arg, '\x00') {
			return errors.New("argv item is too large or contains a NUL byte")
		}
		totalBytes += len(arg)
	}
	if totalBytes > maxCommandArgs*maxArgumentBytes {
		return errors.New("argv is too large")
	}
	if len(command.Env) > maxEnvironmentVars {
		return errors.New("too many container environment variables")
	}
	for key, value := range command.Env {
		if !envKey.MatchString(key) || strings.ContainsAny(value, "\x00\r\n") || len(value) > maxArgumentBytes {
			return errors.New("invalid container environment variable")
		}
	}
	return nil
}
