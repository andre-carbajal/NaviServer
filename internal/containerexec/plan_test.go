package containerexec

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	sdk "github.com/andre-carbajal/NaviServer/plugin-sdk"
)

func validContainerPlan() sdk.ExecutionPlan {
	return sdk.ExecutionPlan{
		Stop:         sdk.StopPlan{Command: "stop", TimeoutSeconds: 30},
		ReadyPattern: "ready",
		Container: &sdk.ContainerPlan{
			Image:       "docker.io/library/eclipse-temurin",
			ImageDigest: "sha256:" + strings.Repeat("a", 64),
			DataMount:   "/srv",
			UID:         1000,
			GID:         1000,
			Installer:   &sdk.ContainerCommand{Command: []string{"/usr/local/bin/install"}, Env: map[string]string{"GAME_VERSION": "1.0"}},
			Runtime:     sdk.ContainerCommand{Command: []string{"/usr/local/bin/start", "--world", "/srv/world"}, Env: map[string]string{"JAVA_TOOL_OPTIONS": "-Xmx1G"}},
			Endpoints:   []sdk.ContainerEndpoint{{Name: "game", Protocol: "tcp", HostPort: 25565, ContainerPort: 25565}},
			Limits:      sdk.ContainerResourceLimits{CPUCores: 2, MemoryBytes: 2 << 30, PIDs: 512},
		},
	}
}

func TestValidatePlanAcceptsPinnedManagedContainerPlan(t *testing.T) {
	if err := ValidatePlan(validContainerPlan()); err != nil {
		t.Fatal(err)
	}
}

func TestValidatePlanRejectsUnsafeOrAmbiguousContainerOptions(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*sdk.ExecutionPlan)
	}{
		{"native-host-path", func(p *sdk.ExecutionPlan) { p.Directory = "/tmp/host" }},
		{"host-preparation", func(p *sdk.ExecutionPlan) { p.Preparation = []sdk.Action{{Method: "install"}} }},
		{"unqualified-image", func(p *sdk.ExecutionPlan) { p.Container.Image = "alpine" }},
		{"mutable-image-tag", func(p *sdk.ExecutionPlan) { p.Container.Image = "docker.io/library/alpine:latest" }},
		{"bad-digest", func(p *sdk.ExecutionPlan) { p.Container.ImageDigest = "sha256:short" }},
		{"path-traversal-image", func(p *sdk.ExecutionPlan) { p.Container.Image = "registry.example/games/../escape" }},
		{"invalid-registry-port", func(p *sdk.ExecutionPlan) { p.Container.Image = "registry.example:99999/games/server" }},
		{"host-mount-path", func(p *sdk.ExecutionPlan) { p.Container.DataMount = "/var/lib/naviserver" }},
		{"root-user", func(p *sdk.ExecutionPlan) { p.Container.UID = 0 }},
		{"relative-command", func(p *sdk.ExecutionPlan) { p.Container.Runtime.Command[0] = "start.sh" }},
		{"container-path-traversal", func(p *sdk.ExecutionPlan) { p.Container.Runtime.Command[0] = "/srv/../tmp/start.sh" }},
		{"nul-argument", func(p *sdk.ExecutionPlan) {
			p.Container.Runtime.Command = append(p.Container.Runtime.Command, "bad\x00arg")
		}},
		{"invalid-env-key", func(p *sdk.ExecutionPlan) { p.Container.Runtime.Env["BAD=KEY"] = "value" }},
		{"newline-env-value", func(p *sdk.ExecutionPlan) { p.Container.Runtime.Env["BAD"] = "one\ntwo" }},
		{"zero-cpu", func(p *sdk.ExecutionPlan) { p.Container.Limits.CPUCores = 0 }},
		{"nan-cpu", func(p *sdk.ExecutionPlan) { p.Container.Limits.CPUCores = math.NaN() }},
		{"infinite-cpu", func(p *sdk.ExecutionPlan) { p.Container.Limits.CPUCores = math.Inf(1) }},
		{"zero-memory", func(p *sdk.ExecutionPlan) { p.Container.Limits.MemoryBytes = 0 }},
		{"oversized-memory", func(p *sdk.ExecutionPlan) { p.Container.Limits.MemoryBytes = uint64(math.MaxInt64) + 1 }},
		{"zero-pids", func(p *sdk.ExecutionPlan) { p.Container.Limits.PIDs = 0 }},
		{"bad-protocol", func(p *sdk.ExecutionPlan) { p.Container.Endpoints[0].Protocol = "sctp" }},
		{"bad-port", func(p *sdk.ExecutionPlan) { p.Container.Endpoints[0].HostPort = 65536 }},
		{"duplicate-port", func(p *sdk.ExecutionPlan) {
			p.Container.Endpoints = append(p.Container.Endpoints, sdk.ContainerEndpoint{Name: "query", Protocol: "tcp", HostPort: 25565, ContainerPort: 25566})
		}},
		{"too-many-endpoints", func(p *sdk.ExecutionPlan) {
			for i := 0; i < maxEndpointCount; i++ {
				p.Container.Endpoints = append(p.Container.Endpoints, sdk.ContainerEndpoint{Name: "extra" + strings.Repeat("x", i+1), Protocol: "udp", HostPort: 30000 + i, ContainerPort: 30000 + i})
			}
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			plan := validContainerPlan()
			test.mutate(&plan)
			if err := ValidatePlan(plan); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func TestValidatePlanAllowsSameHostPortForTCPAndUDP(t *testing.T) {
	plan := validContainerPlan()
	plan.Container.Endpoints = append(plan.Container.Endpoints, sdk.ContainerEndpoint{Name: "discovery", Protocol: "udp", HostPort: 25565, ContainerPort: 25565})
	if err := ValidatePlan(plan); err != nil {
		t.Fatal(err)
	}
}

func TestContainerPlanRejectsUnknownFieldsAtEveryNestingLevel(t *testing.T) {
	for _, raw := range []string{
		`{"image":"docker.io/example/game","unknown":true}`,
		`{"image":"docker.io/example/game","runtime":{"command":["/start"],"unknown":true}}`,
		`{"image":"docker.io/example/game","limits":{"cpuCores":1,"memoryBytes":1,"pids":1,"unknown":true}}`,
	} {
		var plan sdk.ContainerPlan
		if err := json.Unmarshal([]byte(raw), &plan); err == nil {
			t.Fatalf("accepted unknown container field: %s", raw)
		}
	}
}

func TestNativeExecutionPlanRemainsValidWithoutContainer(t *testing.T) {
	if err := ValidatePlan(sdk.ExecutionPlan{Executable: "/srv/start", Directory: "/srv"}); err != nil {
		t.Fatal(err)
	}
}

func TestParseHumanBytes(t *testing.T) {
	for _, test := range []struct {
		value string
		want  uint64
	}{{"0B", 0}, {"1 KiB", 1024}, {"1.5MiB", 1572864}, {"2 kB", 2000}, {"3.5 GiB", 3758096384}} {
		got, err := parseHumanBytes(test.value)
		if err != nil || got != test.want {
			t.Errorf("parseHumanBytes(%q) = %d, %v; want %d", test.value, got, err, test.want)
		}
	}
	for _, value := range []string{"", "NaN MiB", "10 XB", "1e99GiB", "1 MiB junk"} {
		if _, err := parseHumanBytes(value); err == nil {
			t.Errorf("parseHumanBytes(%q) unexpectedly succeeded", value)
		}
	}
}
