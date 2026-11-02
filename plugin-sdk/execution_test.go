package pluginsdk

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestExecutionPlanKeepsContainerBackendAdditiveAndStrict(t *testing.T) {
	var legacy ExecutionPlan
	if err := json.Unmarshal([]byte(`{"executable":"/srv/start","args":[],"directory":"/srv","endpoints":[],"stop":{}}`), &legacy); err != nil {
		t.Fatalf("legacy execution plan failed to decode: %v", err)
	}
	if legacy.Container != nil || legacy.Executable != "/srv/start" {
		t.Fatalf("legacy plan changed: %#v", legacy)
	}

	plan := ExecutionPlan{Container: &ContainerPlan{
		Image: "docker.io/library/game", ImageDigest: "sha256:" + strings.Repeat("a", 64),
		DataMount: "/srv", UID: 1000, GID: 1000,
		Installer: &ContainerCommand{Command: []string{"/usr/local/bin/install"}, Env: map[string]string{"GAME_VERSION": "1.0"}},
		Runtime:   ContainerCommand{Command: []string{"/usr/local/bin/start"}},
		Endpoints: []ContainerEndpoint{{Name: "game", Protocol: "udp", HostPort: 19132, ContainerPort: 19132}},
		Limits:    ContainerResourceLimits{CPUCores: 2, MemoryBytes: 1 << 30, PIDs: 256},
	}}
	raw, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	var decoded ExecutionPlan
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("container execution plan failed to decode: %v", err)
	}
	if decoded.Container == nil || decoded.Container.ImageDigest != plan.Container.ImageDigest || decoded.Container.Installer.Env["GAME_VERSION"] != "1.0" || decoded.Container.Limits.PIDs != 256 {
		t.Fatalf("container plan changed on wire: %#v", decoded.Container)
	}
	if err := json.Unmarshal([]byte(`{"container":{"image":"docker.io/library/game","unknown":true}}`), &decoded); err == nil {
		t.Fatal("unknown container policy field was accepted")
	}
}
