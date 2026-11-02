package containerexec

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
)

const minimumPodmanVersion = "5.8.9"

const MinimumPodmanVersion = minimumPodmanVersion

var (
	ErrUnsupported         = errors.New("container execution is unsupported")
	ErrExecutorUnavailable = errors.New("container execution backend is not initialized")
)

type Capabilities struct {
	Runtime           string   `json:"runtime"`
	Version           string   `json:"version"`
	OS                string   `json:"os"`
	Arch              string   `json:"arch"`
	Rootless          bool     `json:"rootless"`
	CgroupVersion     string   `json:"cgroupVersion"`
	CgroupControllers []string `json:"cgroupControllers"`
	NetworkBackend    string   `json:"networkBackend"`
	OCIRuntime        string   `json:"ociRuntime"`
}

type commandRunner func(context.Context, string, ...string) ([]byte, error)

const maxPodmanOutputBytes = 1 << 20

type boundedBuffer struct {
	bytes.Buffer
	limit     int
	truncated bool
}

func (b *boundedBuffer) Write(data []byte) (int, error) {
	originalLength := len(data)
	remaining := b.limit - b.Len()
	if len(data) > remaining {
		b.truncated = true
	}
	if remaining > 0 {
		if len(data) > remaining {
			data = data[:remaining]
		}
		_, _ = b.Buffer.Write(data)
	}
	return originalLength, nil
}

type versionDocument struct {
	Client struct {
		Version string `json:"Version"`
		OSArch  string `json:"OsArch"`
	} `json:"Client"`
}

type infoDocument struct {
	Host struct {
		Arch              string   `json:"arch"`
		CgroupVersion     string   `json:"cgroupVersion"`
		CgroupControllers []string `json:"cgroupControllers"`
		NetworkBackend    string   `json:"networkBackend"`
		OCIRuntime        struct {
			Name string `json:"name"`
		} `json:"ociRuntime"`
		Security struct {
			Rootless bool `json:"rootless"`
		} `json:"security"`
	} `json:"host"`
}

// Probe discovers the installed rootless Podman capabilities without creating a container.
func Probe(ctx context.Context) (Capabilities, error) {
	binary, err := exec.LookPath("podman")
	if err != nil {
		return Capabilities{}, fmt.Errorf("%w: podman executable was not found", ErrUnsupported)
	}
	return probe(ctx, runtime.GOOS, runtime.GOARCH, binary, runCommand)
}

func probe(ctx context.Context, osName, arch, binary string, run commandRunner) (Capabilities, error) {
	if osName != "linux" || arch != "amd64" {
		return Capabilities{}, fmt.Errorf("%w: only Linux/amd64 is enabled", ErrUnsupported)
	}

	versionBytes, err := run(ctx, binary, "--remote=false", "version", "--format", "json")
	if err != nil {
		return Capabilities{}, fmt.Errorf("inspect Podman version: %w", err)
	}
	var version versionDocument
	if err := json.Unmarshal(versionBytes, &version); err != nil || version.Client.Version == "" {
		return Capabilities{}, fmt.Errorf("%w: Podman returned invalid version metadata", ErrUnsupported)
	}
	if version.Client.OSArch != "linux/amd64" || !versionAtLeast(version.Client.Version, minimumPodmanVersion) {
		return Capabilities{}, fmt.Errorf("%w: requires Podman >= %s for Linux/amd64", ErrUnsupported, minimumPodmanVersion)
	}

	infoBytes, err := run(ctx, binary, "--remote=false", "info", "--format", "json")
	if err != nil {
		return Capabilities{}, fmt.Errorf("inspect Podman host capabilities: %w", err)
	}
	var info infoDocument
	if err := json.Unmarshal(infoBytes, &info); err != nil || info.Host.Arch == "" {
		return Capabilities{}, fmt.Errorf("%w: Podman returned invalid host metadata", ErrUnsupported)
	}
	if info.Host.Arch != "amd64" || !info.Host.Security.Rootless {
		return Capabilities{}, fmt.Errorf("%w: runtime must be rootless on amd64", ErrUnsupported)
	}
	if info.Host.CgroupVersion != "v2" {
		return Capabilities{}, fmt.Errorf("%w: cgroups v2 is required", ErrUnsupported)
	}
	controllers := make(map[string]bool, len(info.Host.CgroupControllers))
	for _, controller := range info.Host.CgroupControllers {
		controllers[controller] = true
	}
	for _, required := range []string{"cpu", "memory", "pids"} {
		if !controllers[required] {
			return Capabilities{}, fmt.Errorf("%w: cgroup controller %s is unavailable", ErrUnsupported, required)
		}
	}
	if info.Host.NetworkBackend != "netavark" {
		return Capabilities{}, fmt.Errorf("%w: netavark is required for the approved rootless network policy", ErrUnsupported)
	}
	if info.Host.OCIRuntime.Name == "" {
		return Capabilities{}, fmt.Errorf("%w: OCI runtime metadata is unavailable", ErrUnsupported)
	}

	return Capabilities{
		Runtime:           "podman",
		Version:           version.Client.Version,
		OS:                osName,
		Arch:              arch,
		Rootless:          true,
		CgroupVersion:     info.Host.CgroupVersion,
		CgroupControllers: append([]string(nil), info.Host.CgroupControllers...),
		NetworkBackend:    info.Host.NetworkBackend,
		OCIRuntime:        info.Host.OCIRuntime.Name,
	}, nil
}

func runCommand(ctx context.Context, binary string, args ...string) ([]byte, error) {
	command := exec.CommandContext(ctx, binary, args...)
	command.Env = localPodmanEnvironment(os.Environ())
	var stdout, stderr boundedBuffer
	stdout.limit, stderr.limit = maxPodmanOutputBytes, maxPodmanOutputBytes
	command.Stdout, command.Stderr = &stdout, &stderr
	if err := command.Run(); err != nil {
		if stderr.Len() != 0 {
			message := stderr.String()
			if stderr.truncated {
				message += "\n[stderr truncated]"
			}
			err = fmt.Errorf("%w: %s", err, message)
		}
		return stdout.Bytes(), err
	}
	return stdout.Bytes(), nil
}

func localPodmanEnvironment(environment []string) []string {
	result := make([]string, 0, len(environment))
	for _, entry := range environment {
		key, _, _ := strings.Cut(entry, "=")
		switch key {
		case "CONTAINER_HOST", "CONTAINER_CONNECTION", "DOCKER_HOST":
			continue
		}
		result = append(result, entry)
	}
	return result
}

func versionAtLeast(current, minimum string) bool {
	parts := func(value string) ([]int, bool) {
		value = strings.TrimPrefix(value, "v")
		if index := strings.IndexAny(value, "-+"); index >= 0 {
			value = value[:index]
		}
		segments := strings.Split(value, ".")
		if len(segments) != 3 {
			return nil, false
		}
		result := make([]int, 3)
		for index, segment := range segments {
			number, err := strconv.Atoi(segment)
			if err != nil || number < 0 {
				return nil, false
			}
			result[index] = number
		}
		return result, true
	}
	actual, valid := parts(current)
	if !valid {
		return false
	}
	wanted, valid := parts(minimum)
	if !valid {
		return false
	}
	for index := range actual {
		if actual[index] != wanted[index] {
			return actual[index] > wanted[index]
		}
	}
	return true
}

// VersionAtLeast exposes the executor's strict semver comparison to preflight consumers.
func VersionAtLeast(current, minimum string) bool {
	return versionAtLeast(current, minimum)
}
