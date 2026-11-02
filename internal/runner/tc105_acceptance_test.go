package runner

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	sdk "github.com/andre-carbajal/NaviServer/plugin-sdk"
	"github.com/google/uuid"
	"naviserver/internal/containerexec"
	"naviserver/internal/storage"
)

// This opt-in acceptance test may run only after explicit human approval. It
// requires a test-only Podman wrapper that pins the game ports to the one
// approved LAN interface; the container is inspected before BDS starts.
func TestContainerExecutorTC105BDS(t *testing.T) {
	if os.Getenv("NAVI_TC105_ENABLE") != "owner-approved-temporary-bds" {
		t.Skip("set NAVI_TC105_ENABLE only for an explicitly authorized disposable BDS acceptance run")
	}
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Fatalf("TC-105 BDS acceptance requires Linux/amd64, got %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	artifactDir := requiredTC105Env(t, "NAVI_TC105_BDS_DIR")
	imageDigest := requiredTC105Env(t, "NAVI_TC105_IMAGE_DIGEST")
	bindIP := requiredTC105Env(t, "NAVI_TC105_BIND_IP")
	controlDir := requiredTC105Env(t, "NAVI_TC105_CONTROL_DIR")
	wrapperPath := requiredTC105Env(t, "NAVI_TC105_PODMAN_WRAPPER")
	gamerTag := requiredTC105Env(t, "NAVI_TC105_GAMERTAG")
	if strings.ContainsAny(gamerTag, "\r\n\x00") {
		t.Fatal("NAVI_TC105_GAMERTAG must be one line")
	}
	if !containerexec.ValidImageDigest(imageDigest) {
		t.Fatal("NAVI_TC105_IMAGE_DIGEST must be an immutable sha256 digest")
	}
	if err := tc105ValidateBind(t, bindIP); err != nil {
		t.Fatal(err)
	}
	resolvedPodman, err := exec.LookPath("podman")
	if err != nil || filepath.Clean(resolvedPodman) != filepath.Clean(wrapperPath) {
		t.Fatalf("PATH must select the test-only explicit LAN bind wrapper before Podman; got %q err=%v", resolvedPodman, err)
	}
	if err := os.MkdirAll(controlDir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, marker := range []string{"phase1.confirm", "phase2.confirm"} {
		if err := os.Remove(filepath.Join(controlDir, marker)); err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Fatal(err)
		}
	}
	const tcpPort, udpPort, containerUDPPort = 19142, 19143, 7551
	if err := tc105CheckPortsFree(bindIP, tcpPort, udpPort); err != nil {
		t.Fatal(err)
	}
	s, _ := pluginSupervisorFixture(t)
	serverID := "one"
	serverDir := filepath.Join(s.ServersPath, serverID)
	if err := tc105CopyPackage(artifactDir, serverDir); err != nil {
		t.Fatalf("stage official BDS into the disposable server directory: %v", err)
	}
	if err := tc105CopyHostCABundle(serverDir); err != nil {
		t.Fatalf("stage the host CA bundle for outbound BDS service TLS: %v", err)
	}
	if err := os.Chmod(filepath.Join(serverDir, "bedrock_server"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(serverDir, "server.properties"), []byte(strings.Join([]string{
		"server-name=NaviServer TC-105 disposable acceptance",
		"gamemode=creative",
		"force-gamemode=true",
		"difficulty=peaceful",
		"allow-cheats=false",
		"max-players=1",
		"online-mode=true",
		"allow-list=true",
		"server-port=19142",
		"server-portv6=19142",
		"transport=nethernet",
		"server-ip=",
		"server-udp-ports=" + bindIP + ":19143:7551",
		"enable-lan-visibility=false",
		"level-name=TC105-disposable",
		"default-player-permission-level=member",
	}, "\n")), 0600); err != nil {
		t.Fatal(err)
	}
	allowlist, err := json.Marshal([]struct {
		IgnoresPlayerLimit bool   `json:"ignoresPlayerLimit"`
		Name               string `json:"name"`
	}{{IgnoresPlayerLimit: false, Name: gamerTag}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(serverDir, "allowlist.json"), allowlist, 0600); err != nil {
		t.Fatal(err)
	}

	engine, err := containerexec.NewEngine()
	if err != nil {
		t.Fatal(err)
	}
	s.containerEngine = engine
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	caps, err := engine.Capabilities(ctx)
	cancel()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("TC-105 host: %+v", caps)
	if !caps.Rootless || caps.OS != "linux" || caps.Arch != "amd64" || caps.CgroupVersion != "v2" || caps.NetworkBackend != "netavark" {
		t.Fatalf("host capabilities do not match the accepted rootless Linux/amd64 tuple: %+v", caps)
	}

	plan := sdk.ExecutionPlan{
		Container: &sdk.ContainerPlan{
			Image: "docker.io/library/ubuntu", ImageDigest: imageDigest, DataMount: "/srv",
			UID: uint32(os.Getuid()), GID: uint32(os.Getgid()),
			Runtime: sdk.ContainerCommand{Command: []string{"/srv/bedrock_server"}, Env: map[string]string{"CURL_CA_BUNDLE": "/srv/ca-certificates.crt", "HOME": "/srv", "LD_LIBRARY_PATH": "/srv", "SSL_CERT_FILE": "/srv/ca-certificates.crt", "TMPDIR": "/tmp"}},
			Endpoints: []sdk.ContainerEndpoint{
				{Name: "nethernet-signaling", Protocol: "tcp", HostPort: tcpPort, ContainerPort: tcpPort},
				{Name: "nethernet-gameplay", Protocol: "udp", HostPort: udpPort, ContainerPort: containerUDPPort},
			},
			Limits: sdk.ContainerResourceLimits{CPUCores: 2, MemoryBytes: 4 * 1024 * 1024 * 1024, PIDs: 256},
		},
		Stop: sdk.StopPlan{Command: "stop", TimeoutSeconds: 60}, ReadyPattern: "Server started",
	}
	planJSON, err := json.Marshal(map[string]any{"containerPlan": plan})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Store.UpdatePluginConfiguration(serverID, planJSON); err != nil {
		t.Fatal(err)
	}
	owner := containerexec.Ownership{ServerID: serverID, ExecutionID: uuid.NewString(), ImageDigest: imageDigest}
	var firstContainerID string
	var cleanupOnce sync.Once
	cleanup := func() {
		cleanupOnce.Do(func() {
			if s.IsRunning(serverID) {
				_ = s.StopServer(serverID)
				if !s.waitForServerToStop(serverID, 70*time.Second) {
					_ = s.KillServer(serverID)
					_ = s.waitForServerToStop(serverID, 15*time.Second)
				}
			}
			cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cleanupCancel()
			containerID := ""
			if journal, journalErr := s.Store.GetContainerExecution(serverID); journalErr == nil && journal != nil && journal.ExecutionID == owner.ExecutionID && journal.ContainerID != "" {
				containerID = journal.ContainerID
			}
			if containerID == "" {
				if info, found, _ := engine.FindOwned(cleanupCtx, owner); found {
					containerID = info.ID
				}
			}
			if containerID != "" {
				if info, inspectErr := engine.InspectOwned(cleanupCtx, containerID, owner); inspectErr == nil {
					if info.Running {
						_ = engine.Kill(cleanupCtx, containerID, owner)
						info, _ = engine.InspectOwned(cleanupCtx, containerID, owner)
					}
					if !info.Running {
						_ = engine.RemoveStopped(cleanupCtx, containerID, owner)
					}
				}
			}
		})
	}
	t.Cleanup(cleanup)

	createCtx, createCancel := context.WithTimeout(context.Background(), 10*time.Minute)
	firstContainerID, err = engine.Create(createCtx, owner, *plan.Container, s.ServersPath, serverID)
	createCancel()
	if err != nil {
		t.Fatal(err)
	}
	firstInspect := tc105Inspect(t, engine.Binary, firstContainerID)
	tc105AssertRuntimePolicy(t, firstInspect, serverDir, bindIP, tcpPort, udpPort, containerUDPPort, 2_000_000_000, 4*1024*1024*1024, 256)
	if err := s.Store.SaveContainerExecution(storage.ContainerExecutionRecord{ServerID: serverID, ExecutionID: owner.ExecutionID, ContainerID: firstContainerID, ImageDigest: imageDigest, State: "created"}); err != nil {
		t.Fatal(err)
	}
	if err := s.StartServer(serverID); err != nil {
		t.Fatal(err)
	}
	if !tc105WaitLog(s, serverID, "Server started", 2*time.Minute) {
		t.Fatalf("BDS did not report Server started in the rootless executor; startup diagnostics:\n%s", tc105StartupDiagnostics(s, serverID))
	}
	tc105AssertNoEffectiveCapabilities(t, engine.Binary, firstContainerID)
	tc105AssertEffectiveCgroups(t, engine.Binary, firstContainerID, 2, 4*1024*1024*1024, 256)
	tc105AssertTCPReachable(t, bindIP, tcpPort)
	fmt.Fprintf(os.Stderr, "TC105_READY phase=1 endpoint=%s:%d tcp-udp=%d container=%s\n", bindIP, tcpPort, udpPort, firstContainerID)
	if err := tc105WaitSignalWithCleanup(controlDir, "phase1.confirm", 60*time.Minute, cleanup); err != nil {
		t.Fatal(err)
	}
	phaseOneHistory := s.HubManager.GetHub(serverID).GetHistorySnapshot()
	if err := s.SendCommand(serverID, "list"); err != nil {
		t.Fatal(err)
	}
	if !tc105WaitPlayerListedAfter(s, serverID, gamerTag, phaseOneHistory, 15*time.Second) {
		t.Fatalf("BDS did not list the approved gamertag %q after phase-one confirmation", gamerTag)
	}
	tc105AssertUDPListener(t, engine.Binary, firstContainerID, containerUDPPort)
	if err := s.StopServer(serverID); err != nil {
		t.Fatal(err)
	}
	if !s.waitForServerToStop(serverID, 70*time.Second) {
		t.Fatal("graceful BDS stop did not complete")
	}
	firstWorld := tc105WorldSummary(t, serverDir)
	t.Logf("TC-105 world after graceful stop: %+v", firstWorld)
	if err := s.PrepareContainerForRestore(context.Background(), serverID, "podman-rootless", imageDigest); err != nil {
		t.Fatalf("remove only the stopped owned container while preserving its bind-mounted world: %v", err)
	}
	if _, err := os.Stat(filepath.Join(serverDir, "worlds", "TC105-disposable", "db", "CURRENT")); err != nil {
		t.Fatalf("world database did not survive removal of its stopped container: %v", err)
	}
	if err := s.StartServer(serverID); err != nil {
		t.Fatal(err)
	}
	if !tc105WaitLog(s, serverID, "Server started", 2*time.Minute) {
		t.Fatalf("BDS did not start from the recreated container; startup diagnostics:\n%s", tc105StartupDiagnostics(s, serverID))
	}
	journal, err := s.Store.GetContainerExecution(serverID)
	if err != nil || journal == nil || journal.ContainerID == "" || journal.ContainerID == firstContainerID || journal.State != "running" {
		t.Fatalf("replacement must use one newly owned runtime while retaining the same server folder: journal=%+v err=%v", journal, err)
	}
	secondContainerID := journal.ContainerID
	secondInspect := tc105Inspect(t, engine.Binary, secondContainerID)
	tc105AssertRuntimePolicy(t, secondInspect, serverDir, bindIP, tcpPort, udpPort, containerUDPPort, 2_000_000_000, 4*1024*1024*1024, 256)
	tc105AssertNoEffectiveCapabilities(t, engine.Binary, secondContainerID)
	tc105AssertEffectiveCgroups(t, engine.Binary, secondContainerID, 2, 4*1024*1024*1024, 256)
	tc105AssertTCPReachable(t, bindIP, tcpPort)
	fmt.Fprintf(os.Stderr, "TC105_READY phase=2 endpoint=%s:%d tcp-udp=%d container=%s\n", bindIP, tcpPort, udpPort, secondContainerID)
	if err := tc105WaitSignalWithCleanup(controlDir, "phase2.confirm", 60*time.Minute, cleanup); err != nil {
		t.Fatal(err)
	}
	phaseTwoHistory := s.HubManager.GetHub(serverID).GetHistorySnapshot()
	if err := s.SendCommand(serverID, "list"); err != nil {
		t.Fatal(err)
	}
	if !tc105WaitPlayerListedAfter(s, serverID, gamerTag, phaseTwoHistory, 15*time.Second) {
		t.Fatalf("BDS did not list the approved gamertag %q after container replacement", gamerTag)
	}
	tc105AssertUDPListener(t, engine.Binary, secondContainerID, containerUDPPort)
	if err := s.KillServer(serverID); err != nil {
		t.Fatal(err)
	}
	if !s.waitForServerToStop(serverID, 15*time.Second) {
		t.Fatal("forced stop did not finish for the owned disposable container")
	}
	forcedInfo, err := engine.InspectOwned(context.Background(), secondContainerID, owner)
	if err != nil || forcedInfo.Running {
		t.Fatalf("forced stop left a live or unowned container: info=%+v err=%v", forcedInfo, err)
	}
	if err := s.StartServer(serverID); err != nil {
		t.Fatal(err)
	}
	if !tc105WaitLog(s, serverID, "Server started", 2*time.Minute) {
		t.Fatalf("the owned container did not recover after forced stop; startup diagnostics:\n%s", tc105StartupDiagnostics(s, serverID))
	}
	recovered, err := s.Store.GetContainerExecution(serverID)
	if err != nil || recovered == nil || recovered.ContainerID != secondContainerID || recovered.State != "running" {
		t.Fatalf("forced-stop recovery duplicated or lost runtime identity: journal=%+v err=%v", recovered, err)
	}
	if err := s.StopServer(serverID); err != nil {
		t.Fatal(err)
	}
	if !s.waitForServerToStop(serverID, 70*time.Second) {
		t.Fatal("final graceful BDS stop did not complete")
	}
	lastWorld := tc105WorldSummary(t, serverDir)
	if lastWorld.FileCount < firstWorld.FileCount || lastWorld.TotalBytes == 0 {
		t.Fatalf("world contents did not remain on the managed bind mount: before=%+v after=%+v", firstWorld, lastWorld)
	}
	t.Logf("TC-105 final world: %+v; first=%s replacement=%s forced-stop/reuse=true; owner confirmed the same edited world after replacement", lastWorld, firstContainerID, secondContainerID)
	if err := s.PrepareContainerForRestore(context.Background(), serverID, "podman-rootless", imageDigest); err != nil {
		t.Fatalf("cleanup the stopped acceptance container without deleting its temporary world: %v", err)
	}
}

func requiredTC105Env(t *testing.T, key string) string {
	t.Helper()
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		t.Fatalf("%s is required for the explicitly authorized TC-105 acceptance run", key)
	}
	return value
}

func tc105ValidateBind(t *testing.T, bindIP string) error {
	t.Helper()
	ip := net.ParseIP(bindIP)
	if ip == nil || ip.To4() == nil || ip.IsLoopback() || ip.IsUnspecified() {
		return fmt.Errorf("TC-105 bind IP must be one explicit non-loopback LAN IPv4 address")
	}
	interfaces, err := net.Interfaces()
	if err != nil {
		return err
	}
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 {
			continue
		}
		addresses, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, address := range addresses {
			var localIP net.IP
			switch value := address.(type) {
			case *net.IPNet:
				localIP = value.IP
			case *net.IPAddr:
				localIP = value.IP
			}
			if localIP != nil && localIP.To4().Equal(ip.To4()) {
				return nil
			}
		}
	}
	return fmt.Errorf("approved bind IP %s is not assigned to an UP host interface", bindIP)
}

func tc105CheckPortsFree(bindIP string, tcpPort, udpPort int) error {
	ip := net.ParseIP(bindIP).To4()
	tcp, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: ip, Port: tcpPort})
	if err != nil {
		return fmt.Errorf("approved TCP port %d is already occupied: %w", tcpPort, err)
	}
	_ = tcp.Close()
	udp, err := net.ListenUDP("udp4", &net.UDPAddr{IP: ip, Port: udpPort})
	if err != nil {
		return fmt.Errorf("approved UDP port %d is already occupied: %w", udpPort, err)
	}
	return udp.Close()
}

func tc105CopyPackage(source, destination string) error {
	return filepath.WalkDir(source, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		relative, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		if relative == "." {
			return nil
		}
		info, err := entry.Info()
		if err != nil || info.Mode()&os.ModeSymlink != 0 {
			return errors.New("official BDS package contains an unreadable entry or symlink")
		}
		target := filepath.Join(destination, relative)
		if entry.IsDir() {
			return os.MkdirAll(target, info.Mode().Perm())
		}
		if !info.Mode().IsRegular() {
			return errors.New("official BDS package contains a non-regular entry")
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, info.Mode().Perm())
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(out, in)
		closeErr := out.Close()
		return errors.Join(copyErr, closeErr)
	})
}

func tc105CopyHostCABundle(destination string) error {
	return tc105CopyCABundleFrom([]string{
		"/etc/ssl/certs/ca-certificates.crt",
		"/etc/pki/ca-trust/extracted/pem/tls-ca-bundle.pem",
		"/etc/pki/tls/certs/ca-bundle.crt",
	}, destination)
}

func tc105CopyCABundleFrom(sources []string, destination string) error {
	var lastErr error
	for _, source := range sources {
		bundle, err := os.ReadFile(source)
		if err != nil {
			lastErr = err
			continue
		}
		if len(bundle) == 0 || !strings.Contains(string(bundle), "-----BEGIN CERTIFICATE-----") {
			lastErr = fmt.Errorf("CA bundle %s is empty or not PEM encoded", source)
			continue
		}
		path := filepath.Join(destination, "ca-certificates.crt")
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if err := os.WriteFile(path, bundle, 0644); err != nil {
			return err
		}
		return nil
	}
	if lastErr == nil {
		lastErr = errors.New("no candidate CA bundle paths configured")
	}
	return fmt.Errorf("no usable host CA bundle: %w", lastErr)
}

func TestTC105CopyCABundleFromUsesFirstPEMFile(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "system-ca.pem")
	want := []byte("-----BEGIN CERTIFICATE-----\nfixture\n-----END CERTIFICATE-----\n")
	if err := os.WriteFile(source, want, 0600); err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(dir, "server")
	if err := os.Mkdir(destination, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(destination, "ca-certificates.crt"), []byte("read-only old bundle"), 0400); err != nil {
		t.Fatal(err)
	}
	if err := tc105CopyCABundleFrom([]string{filepath.Join(dir, "missing.pem"), source}, destination); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(destination, "ca-certificates.crt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Fatalf("copied CA bundle mismatch: got %q want %q", got, want)
	}
}

func tc105Inspect(t *testing.T, binary, id string) map[string]any {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, binary, "--remote=false", "container", "inspect", id)
	command.Env = os.Environ()
	output, err := command.Output()
	if err != nil {
		t.Fatalf("inspect acceptance-owned container: %v", err)
	}
	decoder := json.NewDecoder(strings.NewReader(string(output)))
	decoder.UseNumber()
	var documents []map[string]any
	if err := decoder.Decode(&documents); err != nil || len(documents) != 1 {
		t.Fatalf("invalid container inspection document: %v", err)
	}
	return documents[0]
}

func tc105AssertRuntimePolicy(t *testing.T, document map[string]any, serverDir, bindIP string, tcpPort, udpHostPort, udpContainerPort int, nanoCPUs int64, memoryBytes int64, pids int64) {
	t.Helper()
	host := tc105Object(t, document, "HostConfig")
	if tc105Bool(host, "Privileged") || !tc105Bool(host, "ReadonlyRootfs") {
		t.Fatal("container was privileged or its root filesystem was writable")
	}
	if tc105Number(host, "NanoCpus") != nanoCPUs || tc105Number(host, "Memory") != memoryBytes || tc105Number(host, "PidsLimit") != pids {
		t.Fatalf("container inspect did not show requested resource limits: cpus=%v memory=%v pids=%v", host["NanoCpus"], host["Memory"], host["PidsLimit"])
	}
	if !strings.Contains(strings.ToLower(fmt.Sprint(host["NetworkMode"])), "bridge") {
		t.Fatalf("container network mode is not explicit bridge: %v", host["NetworkMode"])
	}
	capDrops, _ := host["CapDrop"].([]any)
	capAdds, _ := host["CapAdd"].([]any)
	if len(capDrops) == 0 || len(capAdds) != 0 {
		t.Fatalf("container capability set is not dropped without additions: drop=%v add=%v", host["CapDrop"], host["CapAdd"])
	}
	securityOpts, _ := host["SecurityOpt"].([]any)
	noNewPrivileges := false
	for _, value := range securityOpts {
		if strings.Contains(strings.ToLower(fmt.Sprint(value)), "no-new-privileges") {
			noNewPrivileges = true
		}
	}
	if !noNewPrivileges {
		t.Fatalf("container did not enable no-new-privileges: %v", host["SecurityOpt"])
	}
	for _, namePort := range []struct {
		name     string
		port     int
		hostPort int
		proto    string
	}{{"NetherNet TCP", tcpPort, tcpPort, "tcp"}, {"NetherNet UDP", udpContainerPort, udpHostPort, "udp"}} {
		bindings := tc105Object(t, host, "PortBindings")
		entries, _ := bindings[fmt.Sprintf("%d/%s", namePort.port, namePort.proto)].([]any)
		if len(entries) != 1 || tc105ObjectValue(entries[0], "HostIp") != bindIP || tc105ObjectValue(entries[0], "HostPort") != strconv.Itoa(namePort.hostPort) {
			t.Fatalf("%s was not published only on the approved LAN IP %s: %v", namePort.name, bindIP, bindings)
		}
	}
	mounts, _ := document["Mounts"].([]any)
	managedBind := 0
	for _, rawMount := range mounts {
		mount := rawMount.(map[string]any)
		if fmt.Sprint(mount["Type"]) == "bind" {
			managedBind++
			if fmt.Sprint(mount["Source"]) != serverDir || fmt.Sprint(mount["Destination"]) != "/srv" {
				t.Fatalf("unexpected host bind mount: %+v", mount)
			}
		}
		if strings.Contains(strings.ToLower(fmt.Sprint(mount["Source"])), "podman.sock") || strings.Contains(strings.ToLower(fmt.Sprint(mount["Source"])), "docker.sock") {
			t.Fatalf("container runtime socket is mounted: %+v", mount)
		}
	}
	if managedBind != 1 {
		t.Fatalf("expected exactly one managed host bind to /srv, got %d mounts=%v", managedBind, mounts)
	}
}

func tc105Object(t *testing.T, source map[string]any, key string) map[string]any {
	t.Helper()
	value, ok := source[key].(map[string]any)
	if !ok {
		t.Fatalf("container inspect field %s is missing", key)
	}
	return value
}

func tc105ObjectValue(source any, key string) string {
	if object, ok := source.(map[string]any); ok {
		return fmt.Sprint(object[key])
	}
	return ""
}

func tc105Number(source map[string]any, key string) int64 {
	value, ok := source[key].(json.Number)
	if !ok {
		return -1
	}
	parsed, _ := value.Int64()
	return parsed
}

func tc105Bool(source map[string]any, key string) bool {
	value, _ := source[key].(bool)
	return value
}

func tc105AssertEffectiveCgroups(t *testing.T, binary, id string, cores float64, memoryBytes int64, pids int64) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, binary, "--remote=false", "exec", id, "/bin/bash", "-c", "cat /sys/fs/cgroup/cpu.max /sys/fs/cgroup/memory.max /sys/fs/cgroup/pids.max")
	command.Env = os.Environ()
	output, err := command.Output()
	if err != nil {
		t.Fatalf("read effective cgroup limits inside game container: %v", err)
	}
	lines := strings.Fields(string(output))
	if len(lines) != 4 {
		t.Fatalf("unexpected cgroup limit output: %q", output)
	}
	quota, errQuota := strconv.ParseFloat(lines[0], 64)
	period, errPeriod := strconv.ParseFloat(lines[1], 64)
	memory, errMemory := strconv.ParseInt(lines[2], 10, 64)
	pidLimit, errPids := strconv.ParseInt(lines[3], 10, 64)
	if errQuota != nil || errPeriod != nil || errMemory != nil || errPids != nil || period == 0 || quota/period != cores || memory != memoryBytes || pidLimit != pids {
		t.Fatalf("kernel cgroup limits are not effective: got %q want cpu=%v memory=%d pids=%d", output, cores, memoryBytes, pids)
	}
}

func tc105AssertNoEffectiveCapabilities(t *testing.T, binary, id string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, binary, "--remote=false", "exec", id, "/bin/bash", "-c", "grep -E '^(CapEff|CapPrm|CapBnd):' /proc/self/status")
	command.Env = os.Environ()
	output, err := command.Output()
	if err != nil {
		t.Fatalf("inspect container process capabilities: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	if len(lines) != 3 {
		t.Fatalf("unexpected capability status output: %q", output)
	}
	for _, line := range lines {
		fields := strings.Fields(line)
		if len(fields) != 2 {
			t.Fatalf("unexpected capability status line: %q", line)
		}
		value, err := strconv.ParseUint(fields[1], 16, 64)
		if err != nil || value != 0 {
			t.Fatalf("container has non-zero effective/permitted/bounding capabilities: %q", line)
		}
	}
}

func tc105AssertUDPListener(t *testing.T, binary, id string, port int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, binary, "--remote=false", "exec", id, "/bin/bash", "-c", "cat /proc/net/udp /proc/net/udp6")
	command.Env = os.Environ()
	output, err := command.Output()
	if err != nil {
		t.Fatalf("inspect game container UDP sockets: %v", err)
	}
	for _, line := range strings.Split(string(output), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		_, portHex, found := strings.Cut(fields[1], ":")
		if !found {
			continue
		}
		parsed, err := strconv.ParseInt(portHex, 16, 32)
		if err == nil && int(parsed) == port {
			return
		}
	}
	t.Fatalf("the BDS process did not bind its configured UDP port %d", port)
}

func tc105AssertTCPReachable(t *testing.T, bindIP string, port int) {
	t.Helper()
	connection, err := net.DialTimeout("tcp4", net.JoinHostPort(bindIP, strconv.Itoa(port)), 5*time.Second)
	if err != nil {
		t.Fatalf("BDS TCP signaling endpoint is not reachable on the approved LAN IP: %v", err)
	}
	_ = connection.Close()
}

func tc105WaitLog(s *Supervisor, serverID, text string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if tc105LogContains(s, serverID, text) {
			return true
		}
		time.Sleep(200 * time.Millisecond)
	}
	return tc105LogContains(s, serverID, text)
}

func tc105WaitPlayerListedAfter(s *Supervisor, serverID, gamerTag string, previous [][]byte, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		current := s.HubManager.GetHub(serverID).GetHistorySnapshot()
		if tc105PlayerListContains(tc105HistoryDelta(previous, current), gamerTag) {
			return true
		}
		time.Sleep(200 * time.Millisecond)
	}
	return tc105PlayerListContains(tc105HistoryDelta(previous, s.HubManager.GetHub(serverID).GetHistorySnapshot()), gamerTag)
}

func tc105HistoryDelta(previous, current [][]byte) [][]byte {
	maxOverlap := len(previous)
	if len(current) < maxOverlap {
		maxOverlap = len(current)
	}
	for overlap := maxOverlap; overlap > 0; overlap-- {
		matches := true
		for i := 0; i < overlap; i++ {
			if !bytes.Equal(previous[len(previous)-overlap+i], current[i]) {
				matches = false
				break
			}
		}
		if matches {
			return current[overlap:]
		}
	}
	return nil
}

func tc105PlayerListContains(lines [][]byte, gamerTag string) bool {
	name := strings.ToLower(strings.TrimSpace(gamerTag))
	if name == "" {
		return false
	}
	const marker = "players online:"
	for _, raw := range lines {
		line := strings.ToLower(string(raw))
		index := strings.Index(line, marker)
		if index < 0 {
			continue
		}
		prefix := strings.Fields(strings.TrimSpace(line[:index]))
		if len(prefix) == 0 {
			continue
		}
		count, _, ok := strings.Cut(prefix[len(prefix)-1], "/")
		players, err := strconv.Atoi(count)
		if !ok || err != nil || players < 1 {
			continue
		}
		if strings.Contains(line[index+len(marker):], name) {
			return true
		}
	}
	return false
}

func TestTC105PlayerListRequiresAnOnlineApprovedGamertag(t *testing.T) {
	for _, tc := range []struct {
		name string
		line string
		want bool
	}{
		{name: "zero players", line: "There are 0/1 players online:", want: false},
		{name: "different player", line: "There are 1/1 players online: other-player", want: false},
		{name: "approved player", line: "There are 1/1 players online: avian9542", want: true},
		{name: "case-insensitive name", line: "There are 1/1 players online: Avian9542", want: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := tc105PlayerListContains([][]byte{[]byte(tc.line)}, "avian9542")
			if got != tc.want {
				t.Fatalf("tc105PlayerListContains(%q) = %t, want %t", tc.line, got, tc.want)
			}
		})
	}
}

func TestTC105PlayerListWaitIgnoresPreexistingHistory(t *testing.T) {
	previous := [][]byte{
		[]byte("There are 1/1 players online: avian9542"),
		[]byte("server stopped"),
	}
	if got := tc105PlayerListContains(tc105HistoryDelta(previous, previous), "avian9542"); got {
		t.Fatal("preexisting player-list output must not satisfy a later phase")
	}
	current := [][]byte{
		[]byte("There are 1/1 players online: avian9542"),
		[]byte("server stopped"),
		[]byte("There are 1/1 players online: avian9542"),
	}
	if got := tc105PlayerListContains(tc105HistoryDelta(previous, current), "avian9542"); !got {
		t.Fatal("new player-list output should satisfy the phase check")
	}
	truncated := [][]byte{[]byte("server stopped"), []byte("There are 1/1 players online: avian9542")}
	if got := tc105PlayerListContains(tc105HistoryDelta(previous, truncated), "avian9542"); !got {
		t.Fatal("the new line after a retained history suffix should satisfy the phase check")
	}
}

func tc105LogContains(s *Supervisor, serverID, text string) bool {
	for _, line := range s.HubManager.GetHub(serverID).GetHistorySnapshot() {
		if strings.Contains(strings.ToLower(string(line)), strings.ToLower(text)) {
			return true
		}
	}
	return false
}

func tc105StartupDiagnostics(s *Supervisor, serverID string) string {
	return tc105FilteredStartupDiagnostics(s.HubManager.GetHub(serverID).GetHistorySnapshot())
}

func tc105FilteredStartupDiagnostics(lines [][]byte) string {
	var matches []string
	for _, raw := range lines {
		line := strings.TrimSpace(string(raw))
		lower := strings.ToLower(line)
		if strings.Contains(lower, " error]") || strings.Contains(lower, " warning]") ||
			strings.Contains(lower, "waiting for minecraft services") ||
			strings.Contains(lower, "signed in to signaling service successfully") ||
			strings.Contains(lower, "accepting clients on") || strings.Contains(lower, "server started") {
			matches = append(matches, line)
		}
	}
	if len(matches) > 20 {
		matches = matches[len(matches)-20:]
	}
	if len(matches) == 0 {
		return "<no matching startup diagnostics>"
	}
	return strings.Join(matches, "\n")
}

func TestTC105FilteredStartupDiagnosticsAreBoundedAndExcludePlayerLines(t *testing.T) {
	var lines [][]byte
	for i := 0; i < 25; i++ {
		lines = append(lines, []byte("[2026-10-26 21:12:11.000 ERROR] synthetic startup failure"))
	}
	lines = append(lines, []byte("player says: login failed please read my private message"))
	lines = append(lines, []byte("[2026-10-26 21:12:12.000 ERROR] Could not connect to Minecraft services."))
	got := tc105FilteredStartupDiagnostics(lines)
	if strings.Contains(got, "private message") || !strings.Contains(got, "Could not connect to Minecraft services") {
		t.Fatalf("diagnostics should retain startup errors but exclude unrelated player text: %q", got)
	}
	if count := strings.Count(got, "\n") + 1; count != 20 {
		t.Fatalf("diagnostics should be capped at 20 lines, got %d", count)
	}
}

func tc105WaitSignal(controlDir, name string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	nextNotice := time.Now().Add(time.Minute)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(filepath.Join(controlDir, name)); err == nil {
			return nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if time.Now().After(nextNotice) {
			fmt.Fprintf(os.Stderr, "TC105_WAITING_FOR_OWNER signal=%s\n", name)
			nextNotice = time.Now().Add(time.Minute)
		}
		time.Sleep(500 * time.Millisecond)
	}
	return fmt.Errorf("timed out waiting for owner gameplay confirmation %s", name)
}

func tc105WaitSignalWithCleanup(controlDir, name string, timeout time.Duration, cleanup func()) error {
	signals := make(chan os.Signal, 1)
	stop := make(chan struct{})
	signal.Notify(signals, os.Interrupt)
	watcherDone := tc105WatchInterrupt(signals, stop, cleanup, func() { os.Exit(130) })
	defer func() {
		close(stop)
		signal.Stop(signals)
		<-watcherDone
	}()
	return tc105WaitSignal(controlDir, name, timeout)
}

func tc105WatchInterrupt(signals <-chan os.Signal, stop <-chan struct{}, cleanup func(), exit func()) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		select {
		case <-signals:
			cleanup()
			exit()
		case <-stop:
		}
	}()
	return done
}

func TestTC105InterruptCleanupRunsBeforeExit(t *testing.T) {
	signals := make(chan os.Signal, 1)
	stop := make(chan struct{})
	events := make(chan string, 2)
	done := tc105WatchInterrupt(signals, stop, func() { events <- "cleanup" }, func() { events <- "exit" })
	signals <- os.Interrupt
	for _, expected := range []string{"cleanup", "exit"} {
		select {
		case got := <-events:
			if got != expected {
				t.Fatalf("event order = %q, want %q", got, expected)
			}
		case <-time.After(time.Second):
			t.Fatalf("timed out waiting for %q", expected)
		}
	}
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("interrupt watcher did not exit")
	}
}

func TestTC105InterruptWatcherStopsWithoutSignal(t *testing.T) {
	signals := make(chan os.Signal, 1)
	stop := make(chan struct{})
	events := make(chan struct{}, 2)
	done := tc105WatchInterrupt(signals, stop, func() { events <- struct{}{} }, func() { events <- struct{}{} })
	close(stop)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("interrupt watcher did not stop")
	}
	select {
	case <-events:
		t.Fatal("cleanup or exit ran without an interrupt")
	default:
	}
}

type tc105WorldState struct {
	FileCount  int
	TotalBytes int64
	LevelDat   string
	DBCurrent  string
}

func tc105WorldSummary(t *testing.T, serverDir string) tc105WorldState {
	t.Helper()
	root := filepath.Join(serverDir, "worlds", "TC105-disposable")
	var state tc105WorldState
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			return errors.New("world contains an unreadable or non-regular file")
		}
		state.FileCount++
		state.TotalBytes += info.Size()
		if path == filepath.Join(root, "level.dat") {
			state.LevelDat = fmt.Sprintf("%d bytes", info.Size())
		}
		if path == filepath.Join(root, "db", "CURRENT") {
			state.DBCurrent = fmt.Sprintf("%d bytes", info.Size())
		}
		return nil
	})
	if err != nil || state.FileCount == 0 || state.TotalBytes == 0 || state.LevelDat == "" || state.DBCurrent == "" {
		t.Fatalf("expected a generated BDS LevelDB world on the managed bind mount: state=%+v err=%v", state, err)
	}
	return state
}
