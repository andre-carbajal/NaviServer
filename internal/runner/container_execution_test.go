package runner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	sdk "github.com/andre-carbajal/NaviServer/plugin-sdk"
	"naviserver/internal/containerexec"
	"naviserver/internal/storage"
)

const testImageDigest = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

type fakeContainerRuntime struct {
	mu           sync.Mutex
	info         containerexec.ContainerInfo
	owner        containerexec.Ownership
	createCalls  int
	installCalls int
	killCalls    int
	removeCalls  int
	installErr   error
}

func (f *fakeContainerRuntime) Capabilities(context.Context) (containerexec.Capabilities, error) {
	return containerexec.Capabilities{Runtime: "podman", Version: "5.8.9", OS: "linux", Arch: "amd64", Rootless: true, CgroupVersion: "v2", CgroupControllers: []string{"cpu", "memory", "pids"}, NetworkBackend: "netavark", OCIRuntime: "crun"}, nil
}

func (f *fakeContainerRuntime) Create(_ context.Context, owner containerexec.Ownership, _ sdk.ContainerPlan, _ string, _ string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.createCalls++
	f.owner = owner
	f.info = containerexec.ContainerInfo{ID: "0123456789abcdef0123456789abcdef", Status: "created"}
	return f.info.ID, nil
}

func (f *fakeContainerRuntime) Install(_ context.Context, owner containerexec.Ownership, _ sdk.ContainerPlan, stagePath string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.installCalls++
	f.owner = owner
	if err := os.WriteFile(filepath.Join(stagePath, "world.dat"), []byte("installed-world"), 0600); err != nil {
		return nil, err
	}
	return []byte("installer output"), f.installErr
}

func (f *fakeContainerRuntime) FindServer(_ context.Context, serverID string) (containerexec.ContainerInfo, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.info, f.info.ID != "" && f.owner.ServerID == serverID, nil
}

func (f *fakeContainerRuntime) FindOwned(_ context.Context, owner containerexec.Ownership) (containerexec.ContainerInfo, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.info.ID == "" {
		return containerexec.ContainerInfo{}, false, nil
	}
	if f.owner != owner {
		return containerexec.ContainerInfo{}, false, containerexec.ErrOwnershipConflict
	}
	return f.info, true, nil
}

func (f *fakeContainerRuntime) AttachCommand(ctx context.Context, id string, owner containerexec.Ownership, start bool) (*exec.Cmd, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if id != f.info.ID || owner != f.owner {
		return nil, containerexec.ErrOwnershipConflict
	}
	if start {
		f.info.Running, f.info.Status = true, "running"
	}
	return exec.CommandContext(ctx, "/bin/sh", "-c", "printf 'ready\\n'; while IFS= read -r line; do [ \"$line\" = stop ] && exit 0; done"), nil
}

func (f *fakeContainerRuntime) InspectOwned(_ context.Context, id string, owner containerexec.Ownership) (containerexec.ContainerInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if id != f.info.ID || owner != f.owner {
		return containerexec.ContainerInfo{}, containerexec.ErrOwnershipConflict
	}
	return f.info, nil
}

func (f *fakeContainerRuntime) Kill(_ context.Context, id string, owner containerexec.Ownership) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if id != f.info.ID || owner != f.owner {
		return containerexec.ErrOwnershipConflict
	}
	f.killCalls++
	f.info.Running, f.info.Status = false, "exited"
	return nil
}

func (f *fakeContainerRuntime) RemoveStopped(_ context.Context, id string, owner containerexec.Ownership) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.removeCalls++
	if id != f.info.ID || owner != f.owner || f.info.Running {
		return containerexec.ErrOwnershipConflict
	}
	f.info = containerexec.ContainerInfo{}
	f.owner = containerexec.Ownership{}
	return nil
}

func (f *fakeContainerRuntime) Stats(_ context.Context, id string, owner containerexec.Ownership) (containerexec.Stats, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if id != f.info.ID || owner != f.owner || !f.info.Running {
		return containerexec.Stats{}, errors.New("container is not running or owned")
	}
	return containerexec.Stats{CPUPercent: 12.5, MemoryBytes: 1024}, nil
}

func containerPlanJSON(t *testing.T) []byte {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()
	configuration := map[string]any{"containerPlan": map[string]any{
		"container": map[string]any{
			"image": "docker.io/library/game", "imageDigest": testImageDigest, "dataMount": "/srv", "uid": 1000, "gid": 1000,
			"installer": map[string]any{"command": []string{"/srv/install"}},
			"runtime":   map[string]any{"command": []string{"/srv/start"}},
			"endpoints": []map[string]any{{"name": "game", "protocol": "tcp", "hostPort": port, "containerPort": 25565}},
			"limits":    map[string]any{"cpuCores": 2, "memoryBytes": 1073741824, "pids": 128},
		},
		"stop": map[string]any{"command": "stop", "timeoutSeconds": 30}, "readyPattern": "ready", "readinessTimeoutSeconds": 2,
	}}
	raw, err := json.Marshal(configuration)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func containerPlanWithoutInstallerJSON(t *testing.T) []byte {
	t.Helper()
	var config map[string]any
	if err := json.Unmarshal(containerPlanJSON(t), &config); err != nil {
		t.Fatal(err)
	}
	container := config["containerPlan"].(map[string]any)["container"].(map[string]any)
	delete(container, "installer")
	raw, err := json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestContainerExecutionJournalsOwnedIdentityAndReusesStoppedContainer(t *testing.T) {
	s, _ := pluginSupervisorFixture(t)
	serverDir := filepath.Join(s.ServersPath, "one")
	if err := os.RemoveAll(serverDir); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(serverDir, 0755); err != nil {
		t.Fatal(err)
	}
	fake := &fakeContainerRuntime{}
	s.containerEngine = fake
	record, err := s.Store.GetServerByID("one")
	if err != nil || record == nil {
		t.Fatalf("load server: %v", err)
	}
	if err := s.Store.UpdatePluginConfiguration(record.ID, containerPlanJSON(t)); err != nil {
		t.Fatal(err)
	}
	if err := s.StartServer(record.ID); err != nil {
		t.Fatal(err)
	}
	waitPluginCondition(t, func() bool { return s.IsRunning(record.ID) && logContains(s, record.ID, "ready") })
	installedWorld, err := os.ReadFile(filepath.Join(serverDir, "world.dat"))
	if err != nil || string(installedWorld) != "installed-world" {
		t.Fatalf("staged installer was not published: %q %v", installedWorld, err)
	}
	journal, err := s.Store.GetContainerExecution(record.ID)
	if err != nil || journal == nil || journal.State != "running" || journal.ContainerID == "" || journal.ImageDigest != testImageDigest {
		t.Fatalf("running journal = %#v, err=%v", journal, err)
	}
	if err := s.StartServer(record.ID); err == nil {
		t.Fatal("duplicate start while active was accepted")
	}
	stats, err := s.GetServerStats(record.ID)
	if err != nil || stats.CPU != 12.5 || stats.RAM != 1024 {
		t.Fatalf("container stats = %#v, err=%v", stats, err)
	}
	if err := s.StopServer(record.ID); err != nil {
		t.Fatal(err)
	}
	if !s.waitForServerToStop(record.ID, 3*time.Second) {
		t.Fatal("container console attach did not stop")
	}
	journal, err = s.Store.GetContainerExecution(record.ID)
	if err != nil || journal == nil || journal.State != "stopped" {
		t.Fatalf("stopped journal = %#v, err=%v", journal, err)
	}
	if err := s.StartServer(record.ID); err != nil {
		t.Fatalf("restart existing container: %v", err)
	}
	if fake.createCalls != 1 {
		t.Fatalf("container was recreated %d times; want same journaled container", fake.createCalls)
	}
	if fake.installCalls != 1 {
		t.Fatalf("installer was rerun %d times; want one staged install", fake.installCalls)
	}
	if err := s.KillServer(record.ID); err != nil {
		t.Fatal(err)
	}
	if !s.waitForServerToStop(record.ID, 3*time.Second) {
		t.Fatal("forced container stop did not finish")
	}
	if fake.killCalls == 0 {
		t.Fatal("forced stop did not route through the owned runtime")
	}
}

func TestContainerExecutionRefusesMissingJournaledContainerAndInstaller(t *testing.T) {
	s, _ := pluginSupervisorFixture(t)
	fake := &fakeContainerRuntime{}
	s.containerEngine = fake
	record, err := s.Store.GetServerByID("one")
	if err != nil || record == nil {
		t.Fatalf("load server: %v", err)
	}
	if err := s.Store.UpdatePluginConfiguration(record.ID, containerPlanJSON(t)); err != nil {
		t.Fatal(err)
	}
	if err := s.Store.SaveContainerExecution(storage.ContainerExecutionRecord{ServerID: record.ID, ExecutionID: "execution-123", ContainerID: "0123456789abcdef0123456789abcdef", ImageDigest: testImageDigest, State: "stopped"}); err != nil {
		t.Fatal(err)
	}
	if err := s.StartServer(record.ID); !errors.Is(err, containerexec.ErrReconciliationRequired) {
		t.Fatalf("missing-container error = %v", err)
	}
	if fake.createCalls != 0 {
		t.Fatalf("missing journaled container was recreated %d times", fake.createCalls)
	}
	if err := s.Store.DeleteContainerExecution(record.ID, "execution-123"); err != nil {
		t.Fatal(err)
	}
}

func TestContainerInstallerFailurePreservesStageAndDoesNotRetry(t *testing.T) {
	s, _ := pluginSupervisorFixture(t)
	serverDir := filepath.Join(s.ServersPath, "one")
	if err := os.RemoveAll(serverDir); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(serverDir, 0755); err != nil {
		t.Fatal(err)
	}
	fake := &fakeContainerRuntime{installErr: errors.New("installer failed")}
	s.containerEngine = fake
	record, err := s.Store.GetServerByID("one")
	if err != nil || record == nil {
		t.Fatalf("load server: %v", err)
	}
	if err := s.Store.UpdatePluginConfiguration(record.ID, containerPlanJSON(t)); err != nil {
		t.Fatal(err)
	}
	if err := s.StartServer(record.ID); err == nil {
		t.Fatal("failed staged installer was accepted")
	}
	journal, err := s.Store.GetContainerExecution(record.ID)
	if err != nil || journal == nil || journal.State != "install-failed" || journal.InstallStage == "" {
		t.Fatalf("failed installer journal = %#v, err=%v", journal, err)
	}
	preserved, err := os.ReadFile(filepath.Join(s.ServersPath, journal.InstallStage, "world.dat"))
	if err != nil || string(preserved) != "installed-world" {
		t.Fatalf("partial installer output was not preserved: %q %v", preserved, err)
	}
	if err := s.StartServer(record.ID); !errors.Is(err, containerexec.ErrReconciliationRequired) {
		t.Fatalf("restart of interrupted installer = %v", err)
	}
	if fake.installCalls != 1 || fake.createCalls != 0 {
		t.Fatalf("retry executed installer/container unexpectedly: installs=%d creates=%d", fake.installCalls, fake.createCalls)
	}
}

func TestContainerInstallerRecoversPublishedTreeBeforeJournalUpdate(t *testing.T) {
	s, _ := pluginSupervisorFixture(t)
	srv, err := s.Store.GetServerByID("one")
	if err != nil || srv == nil {
		t.Fatalf("load server: %v", err)
	}
	target := filepath.Join(s.ServersPath, srv.FolderName)
	stageName := ".navi-install-execution-123"
	stage := filepath.Join(s.ServersPath, stageName)
	if err := os.Mkdir(stage, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stage, "world.dat"), []byte("installed-world"), 0600); err != nil {
		t.Fatal(err)
	}
	digest, err := stagedTreeDigest(stage)
	if err != nil {
		t.Fatal(err)
	}
	record := storage.ContainerExecutionRecord{ServerID: srv.ID, ExecutionID: "execution-123", ImageDigest: testImageDigest, State: "install-ready", InstallStage: stageName, InstallDigest: digest}
	if err := s.Store.SaveContainerExecution(record); err != nil {
		t.Fatal(err)
	}
	// Simulate a crash after the atomic directory rename but before journal commit.
	if err := os.Remove(target); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(stage, target); err != nil {
		t.Fatal(err)
	}
	if err := s.promoteContainerInstall(srv, &record); err != nil {
		t.Fatal(err)
	}
	contents, err := os.ReadFile(filepath.Join(target, "world.dat"))
	if err != nil || string(contents) != "installed-world" {
		t.Fatalf("published install was lost during reconciliation: %q %v", contents, err)
	}
	journal, err := s.Store.GetContainerExecution(srv.ID)
	if err != nil || journal == nil || journal.State != "installed" || journal.InstallStage != "" || journal.InstallDigest != "" {
		t.Fatalf("reconciled install journal = %#v, err=%v", journal, err)
	}
}

func TestAcquireStoppedRefusesAStillRunningOwnedContainer(t *testing.T) {
	s, _ := pluginSupervisorFixture(t)
	owner := containerexec.Ownership{ServerID: "one", ExecutionID: "execution-123", ImageDigest: testImageDigest}
	fake := &fakeContainerRuntime{owner: owner, info: containerexec.ContainerInfo{ID: "0123456789abcdef0123456789abcdef", Running: true, Status: "running"}}
	s.containerEngine = fake
	if err := s.Store.SaveContainerExecution(storage.ContainerExecutionRecord{ServerID: owner.ServerID, ExecutionID: owner.ExecutionID, ContainerID: fake.info.ID, ImageDigest: owner.ImageDigest, State: "running"}); err != nil {
		t.Fatal(err)
	}
	if release, err := s.AcquireStopped(owner.ServerID); err == nil {
		release()
		t.Fatal("backup/restore lease accepted a still-running container")
	}
	if fake.removeCalls != 0 || !fake.info.Running {
		t.Fatalf("live runtime was modified while stopped lease was denied: removals=%d info=%#v", fake.removeCalls, fake.info)
	}
}

func TestContainerStartRecoversCreateBeforeJournaledID(t *testing.T) {
	s, _ := pluginSupervisorFixture(t)
	fake := &fakeContainerRuntime{
		owner: containerexec.Ownership{ServerID: "one", ExecutionID: "execution-123", ImageDigest: testImageDigest},
		info:  containerexec.ContainerInfo{ID: "0123456789abcdef0123456789abcdef", Status: "created"},
	}
	s.containerEngine = fake
	record, err := s.Store.GetServerByID("one")
	if err != nil || record == nil {
		t.Fatalf("load server: %v", err)
	}
	if err := s.Store.UpdatePluginConfiguration(record.ID, containerPlanWithoutInstallerJSON(t)); err != nil {
		t.Fatal(err)
	}
	if err := s.Store.SaveContainerExecution(storage.ContainerExecutionRecord{ServerID: record.ID, ExecutionID: "execution-123", ImageDigest: testImageDigest, State: "creating"}); err != nil {
		t.Fatal(err)
	}
	if err := s.StartServer(record.ID); err != nil {
		t.Fatal(err)
	}
	waitPluginCondition(t, func() bool { return s.IsRunning(record.ID) })
	journal, err := s.Store.GetContainerExecution(record.ID)
	if err != nil || journal == nil || journal.ContainerID != fake.info.ID || fake.createCalls != 0 {
		t.Fatalf("create-before-persist recovery = %#v, creates=%d, err=%v", journal, fake.createCalls, err)
	}
	if err := s.KillServer(record.ID); err != nil {
		t.Fatal(err)
	}
}

func TestContainerStartBlocksImageUpdateAndForeignRuntimeIdentity(t *testing.T) {
	for _, mode := range []string{"image-change", "foreign-owner"} {
		t.Run(mode, func(t *testing.T) {
			s, _ := pluginSupervisorFixture(t)
			fake := &fakeContainerRuntime{}
			s.containerEngine = fake
			record, err := s.Store.GetServerByID("one")
			if err != nil || record == nil {
				t.Fatalf("load server: %v", err)
			}
			if err := s.Store.UpdatePluginConfiguration(record.ID, containerPlanWithoutInstallerJSON(t)); err != nil {
				t.Fatal(err)
			}
			owner := containerexec.Ownership{ServerID: record.ID, ExecutionID: "execution-123", ImageDigest: testImageDigest}
			if mode == "image-change" {
				owner.ImageDigest = "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
				if err := s.Store.SaveContainerExecution(storage.ContainerExecutionRecord{ServerID: record.ID, ExecutionID: owner.ExecutionID, ContainerID: "0123456789abcdef0123456789abcdef", ImageDigest: owner.ImageDigest, State: "stopped"}); err != nil {
					t.Fatal(err)
				}
				if err := s.StartServer(record.ID); !errors.Is(err, containerexec.ErrReconciliationRequired) {
					t.Fatalf("image change error = %v", err)
				}
			} else {
				if err := s.Store.SaveContainerExecution(storage.ContainerExecutionRecord{ServerID: record.ID, ExecutionID: owner.ExecutionID, ContainerID: "0123456789abcdef0123456789abcdef", ImageDigest: owner.ImageDigest, State: "stopped"}); err != nil {
					t.Fatal(err)
				}
				fake.owner = owner
				fake.owner.ExecutionID = "another-execution"
				fake.info = containerexec.ContainerInfo{ID: "0123456789abcdef0123456789abcdef", Status: "exited"}
				if err := s.StartServer(record.ID); !errors.Is(err, containerexec.ErrOwnershipConflict) {
					t.Fatalf("foreign runtime error = %v", err)
				}
			}
			if fake.createCalls != 0 {
				t.Fatalf("unsafe update or foreign container caused %d creates", fake.createCalls)
			}
		})
	}
}

func TestContainerExecutionPlanHostFieldsCannotRunPreparationBeforeRejection(t *testing.T) {
	s, _ := pluginSupervisorFixture(t)
	record, err := s.Store.GetServerByID("one")
	if err != nil || record == nil {
		t.Fatalf("load server: %v", err)
	}
	config := fmt.Sprintf(`{"containerPlan":{"executable":"/bin/true","container":{"image":"docker.io/library/game","imageDigest":"%s","dataMount":"/srv","uid":1000,"gid":1000,"runtime":{"command":["/srv/start"]},"endpoints":[{"name":"game","protocol":"tcp","hostPort":25565,"containerPort":25565}],"limits":{"cpuCores":2,"memoryBytes":1073741824,"pids":128}},"preparation":[{"method":"should-not-run"}],"stop":{"command":"stop","timeoutSeconds":30},"readyPattern":"ready"}}`, testImageDigest)
	if err := s.Store.UpdatePluginConfiguration(record.ID, []byte(config)); err != nil {
		t.Fatal(err)
	}
	// The core rejects the mixed plan before attempting its provider action.
	if err := s.StartServer(record.ID); err == nil || !strings.Contains(err.Error(), "native host execution fields") {
		t.Fatalf("mixed plan error = %v", err)
	}
}

var _ containerRuntime = (*fakeContainerRuntime)(nil)
