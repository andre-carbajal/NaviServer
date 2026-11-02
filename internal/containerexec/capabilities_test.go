package containerexec

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
)

type fakeRuntime struct {
	version []byte
	info    []byte
	err     error
	calls   [][]string
}

func (f *fakeRuntime) run(_ context.Context, binary string, args ...string) ([]byte, error) {
	f.calls = append(f.calls, append([]string{binary}, args...))
	if f.err != nil {
		return nil, f.err
	}
	switch strings.Join(args, " ") {
	case "--remote=false version --format json":
		return f.version, nil
	case "--remote=false info --format json":
		return f.info, nil
	default:
		return nil, errors.New("unexpected Podman command")
	}
}

func runtimeFixture(version, osArch, arch, cgroup string, controllers []string, rootless bool, network, oci string) *fakeRuntime {
	versionData, _ := json.Marshal(map[string]any{"Client": map[string]any{"Version": version, "OsArch": osArch}})
	infoData, _ := json.Marshal(map[string]any{"host": map[string]any{
		"arch": arch, "cgroupVersion": cgroup, "cgroupControllers": controllers,
		"networkBackend": network, "ociRuntime": map[string]any{"name": oci},
		"security": map[string]any{"rootless": rootless},
	}})
	return &fakeRuntime{version: versionData, info: infoData}
}

func TestProbeAcceptsRootlessPodmanWithEnforceableControllers(t *testing.T) {
	fake := runtimeFixture("5.8.9", "linux/amd64", "amd64", "v2", []string{"cpu", "memory", "pids"}, true, "netavark", "crun")
	caps, err := probe(context.Background(), "linux", "amd64", "/usr/bin/podman", fake.run)
	if err != nil {
		t.Fatal(err)
	}
	if caps.Runtime != "podman" || caps.Version != "5.8.9" || !caps.Rootless || caps.CgroupVersion != "v2" || caps.NetworkBackend != "netavark" || caps.OCIRuntime != "crun" {
		t.Fatalf("unexpected capabilities: %#v", caps)
	}
	if want := [][]string{{"/usr/bin/podman", "--remote=false", "version", "--format", "json"}, {"/usr/bin/podman", "--remote=false", "info", "--format", "json"}}; !reflect.DeepEqual(fake.calls, want) {
		t.Fatalf("commands = %#v, want read-only probes %#v", fake.calls, want)
	}
}

func TestLocalPodmanEnvironmentRemovesRemoteSocketOverrides(t *testing.T) {
	got := localPodmanEnvironment([]string{"PATH=/usr/bin", "CONTAINER_HOST=unix:///tmp/podman.sock", "CONTAINER_CONNECTION=remote", "DOCKER_HOST=tcp://remote:2375", "LANG=C"})
	if want := []string{"PATH=/usr/bin", "LANG=C"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("environment = %#v, want %#v", got, want)
	}
}

func TestBoundedBufferCapsSubprocessOutput(t *testing.T) {
	buffer := boundedBuffer{limit: maxPodmanOutputBytes}
	input := make([]byte, maxPodmanOutputBytes+1)
	written, err := buffer.Write(input)
	if err != nil || written != len(input) || buffer.Len() != maxPodmanOutputBytes || !buffer.truncated {
		t.Fatalf("bounded write = %d bytes retained, truncated=%t, %v; want %d of %d", buffer.Len(), buffer.truncated, err, maxPodmanOutputBytes, len(input))
	}
}

func TestProbeRejectsUnsupportedPlatformBeforeRunningPodman(t *testing.T) {
	for _, platform := range []struct{ os, arch string }{{"windows", "amd64"}, {"linux", "arm64"}} {
		t.Run(platform.os+"/"+platform.arch, func(t *testing.T) {
			fake := runtimeFixture("5.8.9", "linux/amd64", "amd64", "v2", []string{"cpu", "memory", "pids"}, true, "netavark", "crun")
			_, err := probe(context.Background(), platform.os, platform.arch, "podman", fake.run)
			if !errors.Is(err, ErrUnsupported) {
				t.Fatalf("error = %v, want ErrUnsupported", err)
			}
			if len(fake.calls) != 0 {
				t.Fatalf("ran Podman on unsupported platform: %#v", fake.calls)
			}
		})
	}
}

func TestProbeRejectsMissingIsolationAndLimitCapabilities(t *testing.T) {
	tests := []struct {
		name string
		fake *fakeRuntime
	}{
		{"old-podman", runtimeFixture("5.8.8", "linux/amd64", "amd64", "v2", []string{"cpu", "memory", "pids"}, true, "netavark", "crun")},
		{"wrong-client-architecture", runtimeFixture("5.8.9", "linux/arm64", "amd64", "v2", []string{"cpu", "memory", "pids"}, true, "netavark", "crun")},
		{"wrong-host-architecture", runtimeFixture("5.8.9", "linux/amd64", "arm64", "v2", []string{"cpu", "memory", "pids"}, true, "netavark", "crun")},
		{"rootful", runtimeFixture("5.8.9", "linux/amd64", "amd64", "v2", []string{"cpu", "memory", "pids"}, false, "netavark", "crun")},
		{"cgroup-v1", runtimeFixture("5.8.9", "linux/amd64", "amd64", "v1", []string{"cpu", "memory", "pids"}, true, "netavark", "crun")},
		{"missing-cpu", runtimeFixture("5.8.9", "linux/amd64", "amd64", "v2", []string{"memory", "pids"}, true, "netavark", "crun")},
		{"missing-memory", runtimeFixture("5.8.9", "linux/amd64", "amd64", "v2", []string{"cpu", "pids"}, true, "netavark", "crun")},
		{"missing-pids", runtimeFixture("5.8.9", "linux/amd64", "amd64", "v2", []string{"cpu", "memory"}, true, "netavark", "crun")},
		{"wrong-network-backend", runtimeFixture("5.8.9", "linux/amd64", "amd64", "v2", []string{"cpu", "memory", "pids"}, true, "cni", "crun")},
		{"missing-oci-runtime", runtimeFixture("5.8.9", "linux/amd64", "amd64", "v2", []string{"cpu", "memory", "pids"}, true, "netavark", "")},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := probe(context.Background(), "linux", "amd64", "podman", test.fake.run)
			if !errors.Is(err, ErrUnsupported) {
				t.Fatalf("error = %v, want ErrUnsupported", err)
			}
		})
	}
}

func TestProbeRejectsMalformedAndFailedRuntimeInspection(t *testing.T) {
	t.Run("malformed-version", func(t *testing.T) {
		fake := &fakeRuntime{version: []byte("{"), info: []byte("{}")}
		_, err := probe(context.Background(), "linux", "amd64", "podman", fake.run)
		if !errors.Is(err, ErrUnsupported) {
			t.Fatalf("error = %v, want ErrUnsupported", err)
		}
	})
	t.Run("inspection-failed", func(t *testing.T) {
		fake := runtimeFixture("5.8.9", "linux/amd64", "amd64", "v2", []string{"cpu", "memory", "pids"}, true, "netavark", "crun")
		fake.err = errors.New("command failed")
		_, err := probe(context.Background(), "linux", "amd64", "podman", fake.run)
		if err == nil || !strings.Contains(err.Error(), "inspect Podman version") {
			t.Fatalf("error = %v, want version inspection failure", err)
		}
	})
}

func TestVersionAtLeast(t *testing.T) {
	for _, test := range []struct {
		current string
		want    bool
	}{{"5.8.9", true}, {"5.9.0", true}, {"6.0.0", true}, {"5.8.8", false}, {"5.7.99", false}, {"unknown", false}, {"5.8", false}} {
		if got := versionAtLeast(test.current, minimumPodmanVersion); got != test.want {
			t.Errorf("versionAtLeast(%q) = %t, want %t", test.current, got, test.want)
		}
	}
}
