package containerexec

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	sdk "github.com/andre-carbajal/NaviServer/plugin-sdk"
)

type recordingPodman struct {
	outputs map[string][]byte
	errors  map[string]error
	calls   [][]string
}

func (p *recordingPodman) run(_ context.Context, _ string, args ...string) ([]byte, error) {
	copyArgs := append([]string(nil), args...)
	p.calls = append(p.calls, copyArgs)
	key := strings.Join(args, " ")
	if err := p.errors[key]; err != nil {
		return nil, err
	}
	return p.outputs[key], nil
}

func ownedInspection(owner Ownership, running bool) []byte {
	labels := map[string]string{managedLabel: managedLabelValue, serverLabel: owner.ServerID, executionLabel: owner.ExecutionID, digestLabel: owner.ImageDigest}
	document := inspectDocument{ID: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"}
	document.Config.Labels = labels
	document.State.Running = running
	document.State.Status = "running"
	raw, _ := json.Marshal([]inspectDocument{document})
	return raw
}

func testEngine(podman *recordingPodman) *Engine {
	return &Engine{Binary: "/usr/bin/podman", run: podman.run}
}

func supportedPodmanProbeOutputs() map[string][]byte {
	return map[string][]byte{
		"--remote=false version --format json": []byte(`{"Client":{"Version":"5.8.9","OsArch":"linux/amd64"}}`),
		"--remote=false info --format json":    []byte(`{"host":{"arch":"amd64","cgroupVersion":"v2","cgroupControllers":["cpu","memory","pids"],"networkBackend":"netavark","ociRuntime":{"name":"crun"},"security":{"rootless":true}}}`),
	}
}

func TestCreateArgsEnforceCoreOwnedRootlessPolicy(t *testing.T) {
	plan := validContainerPlan().Container
	plan.Endpoints = []sdk.ContainerEndpoint{
		{Name: "game-tcp", Protocol: "tcp", HostPort: 19132, ContainerPort: 19132},
		{Name: "game-udp", Protocol: "udp", HostPort: 19132, ContainerPort: 7551},
	}
	owner := Ownership{ServerID: "server-123", ExecutionID: "execution-456", ImageDigest: plan.ImageDigest}
	args, err := createArgs(owner, *plan, "/home/operator/naviserver/servers/server-123")
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(args, "\n")
	for _, required := range []string{
		"create", "--label\nio.naviserver.managed=true", "--label\nio.naviserver.server-id=server-123",
		"--label\nio.naviserver.execution-id=execution-456", "--label\nio.naviserver.image-digest=" + plan.ImageDigest,
		"--network=bridge", "--userns=keep-id", "--user\n1000:1000", "--cap-drop=all", "--security-opt=no-new-privileges",
		"--read-only", "--tmpfs=/tmp:rw,noexec,nosuid,size=64m", "--volume\n/home/operator/naviserver/servers/server-123:/srv:Z,rw",
		"--cpus\n2", "--memory\n2147483648", "--pids-limit\n512",
		"--publish\n19132:19132/tcp", "--publish\n19132:7551/udp",
		"--env\nJAVA_TOOL_OPTIONS=-Xmx1G", "docker.io/library/eclipse-temurin@" + plan.ImageDigest,
		"/usr/local/bin/start", "--world", "/srv/world",
	} {
		if !strings.Contains(joined, required) {
			t.Errorf("Podman argv missing %q:\n%s", required, joined)
		}
	}
	for _, forbidden := range []string{"--privileged", "podman.sock", "docker.sock", ":U", "--network=host", "--volume=/"} {
		if strings.Contains(joined, forbidden) {
			t.Errorf("Podman argv contains forbidden option %q:\n%s", forbidden, joined)
		}
	}
	imageIndex := -1
	for index, arg := range args {
		if arg == "docker.io/library/eclipse-temurin@"+plan.ImageDigest {
			imageIndex = index
			break
		}
	}
	if imageIndex < 0 || imageIndex+1 >= len(args) || args[imageIndex+1] != "/usr/local/bin/start" {
		t.Fatalf("runtime argv is not placed after immutable image: %#v", args)
	}
}

func TestInstallUsesPinnedImageAndDisposableContainerWithOnlyManagedBindMount(t *testing.T) {
	root := t.TempDir()
	stage := filepath.Join(root, "stage")
	if err := os.Mkdir(stage, 0700); err != nil {
		t.Fatal(err)
	}
	plan := validContainerPlan().Container
	owner := Ownership{ServerID: "server-123", ExecutionID: "execution-456", ImageDigest: plan.ImageDigest}
	outputs := supportedPodmanProbeOutputs()
	outputs["--remote=false run --rm"] = []byte("ok")
	fake := &recordingPodman{outputs: outputs}
	engine := testEngine(fake)
	if _, err := engine.Install(context.Background(), owner, *plan, stage); err != nil {
		t.Fatal(err)
	}
	if len(fake.calls) != 4 || fake.calls[0][1] != "version" || fake.calls[1][1] != "info" || fake.calls[2][1] != "pull" || fake.calls[3][1] != "run" {
		t.Fatalf("install commands = %#v", fake.calls)
	}
	joined := strings.Join(fake.calls[3], "\n")
	for _, required := range []string{
		"run", "--rm", "--network=bridge", "--userns=keep-id:uid=1000,gid=1000", "--user\n1000:1000",
		"--cap-drop=all", "--security-opt=no-new-privileges", "--read-only", "--pull=never",
		"--volume\n" + stage + ":/srv:Z,rw", "docker.io/library/eclipse-temurin@" + owner.ImageDigest,
		"/usr/local/bin/install",
	} {
		if !strings.Contains(joined, required) {
			t.Errorf("installer argv missing %q:\n%s", required, joined)
		}
	}
	for _, forbidden := range []string{"--publish", "--privileged", "--network=host", "--volume\n" + stage + ":/srv:Z,rw,U", "podman.sock", "docker.sock"} {
		if strings.Contains(joined, forbidden) {
			t.Errorf("installer argv contains forbidden option %q", forbidden)
		}
	}
}

func TestInstallerImagePullFailureDoesNotRunInstaller(t *testing.T) {
	stage := t.TempDir()
	plan := validContainerPlan().Container
	owner := Ownership{ServerID: "server-123", ExecutionID: "execution-456", ImageDigest: plan.ImageDigest}
	pull := "--remote=false pull --quiet " + plan.Image + "@" + plan.ImageDigest
	outputs := supportedPodmanProbeOutputs()
	fake := &recordingPodman{outputs: outputs, errors: map[string]error{pull: errors.New("registry unavailable")}}
	if _, err := testEngine(fake).Install(context.Background(), owner, *plan, stage); err == nil {
		t.Fatal("expected pinned image pull failure")
	}
	if len(fake.calls) != 3 || fake.calls[0][1] != "version" || fake.calls[1][1] != "info" || fake.calls[2][1] != "pull" {
		t.Fatalf("installer was invoked despite failed image pull: %#v", fake.calls)
	}
}

func TestInstallRejectsRootfulPodmanBeforePullingImage(t *testing.T) {
	stage := t.TempDir()
	plan := validContainerPlan().Container
	owner := Ownership{ServerID: "server-123", ExecutionID: "execution-456", ImageDigest: plan.ImageDigest}
	outputs := supportedPodmanProbeOutputs()
	outputs["--remote=false info --format json"] = []byte(`{"host":{"arch":"amd64","cgroupVersion":"v2","cgroupControllers":["cpu","memory","pids"],"networkBackend":"netavark","ociRuntime":{"name":"crun"},"security":{"rootless":false}}}`)
	fake := &recordingPodman{outputs: outputs}
	if _, err := testEngine(fake).Install(context.Background(), owner, *plan, stage); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("rootful installer returned %v, want ErrUnsupported", err)
	}
	if len(fake.calls) != 2 {
		t.Fatalf("rootful runtime reached image pull or installer: %#v", fake.calls)
	}
}

func TestCreateArgsRejectOwnershipDigestMismatchAndVolumeDelimiters(t *testing.T) {
	plan := *validContainerPlan().Container
	owner := Ownership{ServerID: "server-123", ExecutionID: "execution-456", ImageDigest: plan.ImageDigest}
	owner.ImageDigest = "sha256:" + strings.Repeat("b", 64)
	if _, err := createArgs(owner, plan, "/srv/server-123"); err == nil {
		t.Fatal("accepted owner/image digest mismatch")
	}
	owner.ImageDigest = plan.ImageDigest
	if _, err := createArgs(owner, plan, "/srv/server,123"); err == nil {
		t.Fatal("accepted a volume delimiter in the host path")
	}
}

func TestCreateRejectsVolumeDelimiterBeforePullingImage(t *testing.T) {
	root := filepath.Join(t.TempDir(), "server,root")
	instance := filepath.Join(root, "server-123")
	if err := os.MkdirAll(instance, 0700); err != nil {
		t.Fatal(err)
	}
	plan := validContainerPlan().Container
	owner := Ownership{ServerID: "server-123", ExecutionID: "execution-456", ImageDigest: plan.ImageDigest}
	fake := &recordingPodman{outputs: supportedPodmanProbeOutputs()}
	if _, err := testEngine(fake).Create(context.Background(), owner, *plan, root, "server-123"); err == nil {
		t.Fatal("expected invalid Podman volume path to be rejected")
	}
	if len(fake.calls) != 2 || fake.calls[0][1] != "version" || fake.calls[1][1] != "info" {
		t.Fatalf("invalid path reached image pull or create: %#v", fake.calls)
	}
}

func TestManagedInstancePathConfinesExistingDirectories(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "server"), 0700); err != nil {
		t.Fatal(err)
	}
	path, err := managedInstancePath(root, "server")
	if err != nil || path != filepath.Join(root, "server") {
		t.Fatalf("managed path = %q, %v", path, err)
	}
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	if _, err := managedInstancePath(root, "link"); err == nil {
		t.Fatal("accepted symlinked instance path")
	}
	if _, err := managedInstancePath(root, "../outside"); err == nil {
		t.Fatal("accepted path traversal")
	}
}

func TestInspectOwnedRejectsForeignLabelsAndUsesLocalPodman(t *testing.T) {
	owner := Ownership{ServerID: "server-123", ExecutionID: "execution-456", ImageDigest: "sha256:" + strings.Repeat("a", 64)}
	id := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	fake := &recordingPodman{outputs: map[string][]byte{"--remote=false container inspect " + id: ownedInspection(owner, true)}}
	engine := testEngine(fake)
	info, err := engine.InspectOwned(context.Background(), id, owner)
	if err != nil || !info.Running || info.ID != id {
		t.Fatalf("inspect = %#v, %v", info, err)
	}
	if want := [][]string{{"--remote=false", "container", "inspect", id}}; !reflect.DeepEqual(fake.calls, want) {
		t.Fatalf("calls = %#v, want local inspection %#v", fake.calls, want)
	}
	owner.ServerID = "another-server"
	if _, err := engine.InspectOwned(context.Background(), id, owner); !errors.Is(err, ErrOwnershipConflict) {
		t.Fatalf("foreign label error = %v", err)
	}
}

func TestFindOwnedReconcilesByStableExecutionLabel(t *testing.T) {
	owner := Ownership{ServerID: "server-123", ExecutionID: "execution-456", ImageDigest: "sha256:" + strings.Repeat("a", 64)}
	id := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	fake := &recordingPodman{outputs: map[string][]byte{
		"--remote=false ps --all --quiet --no-trunc --filter label=" + managedLabel + "=" + managedLabelValue + " --filter label=" + executionLabel + "=execution-456": []byte(id + "\n"),
		"--remote=false container inspect " + id: ownedInspection(owner, false),
	}}
	info, found, err := testEngine(fake).FindOwned(context.Background(), owner)
	if err != nil || !found || info.Running {
		t.Fatalf("reconcile = %#v, found=%t, err=%v", info, found, err)
	}
}

func TestAttachCommandIsLocalAndRequiresOwnedContainer(t *testing.T) {
	owner := Ownership{ServerID: "server-123", ExecutionID: "execution-456", ImageDigest: "sha256:" + strings.Repeat("a", 64)}
	id := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	fake := &recordingPodman{outputs: map[string][]byte{"--remote=false container inspect " + id: ownedInspection(owner, false)}}
	command, err := testEngine(fake).AttachCommand(context.Background(), id, owner, true)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"/usr/bin/podman", "--remote=false", "start", "--attach", "--interactive", id}
	if !reflect.DeepEqual(command.Args, want) {
		t.Fatalf("attach argv = %#v, want %#v", command.Args, want)
	}
	owner.ExecutionID = "foreign"
	if _, err := testEngine(fake).AttachCommand(context.Background(), id, owner, true); !errors.Is(err, ErrOwnershipConflict) {
		t.Fatalf("foreign attach error = %v", err)
	}
}

func TestStopKillAndRemoveVerifyOwnerAndNeverDeleteVolumes(t *testing.T) {
	owner := Ownership{ServerID: "server-123", ExecutionID: "execution-456", ImageDigest: "sha256:" + strings.Repeat("a", 64)}
	id := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	fake := &recordingPodman{outputs: map[string][]byte{"--remote=false container inspect " + id: ownedInspection(owner, true)}}
	engine := testEngine(fake)
	if err := engine.Stop(context.Background(), id, owner, 30); err != nil {
		t.Fatal(err)
	}
	if err := engine.Kill(context.Background(), id, owner); err != nil {
		t.Fatal(err)
	}
	// A stopped inspection is substituted for the removal assertion.
	stopped := ownedInspection(owner, false)
	fake.outputs["--remote=false container inspect "+id] = stopped
	if err := engine.RemoveStopped(context.Background(), id, owner); err != nil {
		t.Fatal(err)
	}
	for _, call := range fake.calls {
		if len(call) > 1 && call[1] == "rm" {
			if strings.Contains(strings.Join(call, " "), "-v") {
				t.Fatalf("remove command would delete a volume: %#v", call)
			}
		}
	}
}

func TestStartInspectsOwnershipAndStartsOnlyStoppedContainer(t *testing.T) {
	owner := Ownership{ServerID: "server-123", ExecutionID: "execution-456", ImageDigest: "sha256:" + strings.Repeat("a", 64)}
	id := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	fake := &recordingPodman{outputs: map[string][]byte{"--remote=false container inspect " + id: ownedInspection(owner, false)}}
	if err := testEngine(fake).Start(context.Background(), id, owner); err != nil {
		t.Fatal(err)
	}
	want := [][]string{{"--remote=false", "container", "inspect", id}, {"--remote=false", "start", id}}
	if !reflect.DeepEqual(fake.calls, want) {
		t.Fatalf("start commands = %#v, want %#v", fake.calls, want)
	}

	fake.calls = nil
	fake.outputs["--remote=false container inspect "+id] = ownedInspection(owner, true)
	if err := testEngine(fake).Start(context.Background(), id, owner); err != nil || len(fake.calls) != 1 {
		t.Fatalf("running container was restarted: calls=%#v err=%v", fake.calls, err)
	}
}

func TestStatsUsesOwnedContainerAndParsesPodmanUnits(t *testing.T) {
	owner := Ownership{ServerID: "server-123", ExecutionID: "execution-456", ImageDigest: "sha256:" + strings.Repeat("a", 64)}
	id := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	fake := &recordingPodman{outputs: map[string][]byte{
		"--remote=false container inspect " + id:                                     ownedInspection(owner, true),
		"--remote=false stats --no-stream --format {{.CPUPerc}}|{{.MemUsage}} " + id: []byte("12.5%|1.5MiB / 2GiB\n"),
	}}
	stats, err := testEngine(fake).Stats(context.Background(), id, owner)
	if err != nil || stats.CPUPercent != 12.5 || stats.MemoryBytes != 1572864 {
		t.Fatalf("stats = %#v, %v", stats, err)
	}
}
