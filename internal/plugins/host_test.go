package plugins

import (
	"context"
	"encoding/json"
	sdk "github.com/andre-carbajal/naviserver-plugin-sdk"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"time"
)

// A Python plugin proves that framing and the host do not depend on Go runtime types.
func TestHostPythonCrashDoesNotOwnGame(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 unavailable")
	}
	if runtime.GOOS == "windows" {
		t.Skip("Unix shebang fixture")
	}
	dir := t.TempDir()
	m := sdk.Manifest{SchemaVersion: 1, ID: "fixture", Name: "Fixture", Version: "1.0.0", NaviServerRange: "*", ProtocolMajor: 1, Platforms: []sdk.Platform{{OS: runtime.GOOS, Arch: runtime.GOARCH}}, EntryPoint: "plugin", Types: []sdk.ServerType{{ID: "fake", Name: "Fake", Configuration: sdk.Schema{Type: "object"}}}}
	b, _ := json.Marshal(m)
	script := "#!" + python + "\n" + `import sys,json,os
manifest=json.loads(` + string(mustJSON(string(b))) + `)
while True:
    line=sys.stdin.buffer.readline()
    if not line: break
    size=int(line.decode().split(":",1)[1])
    assert sys.stdin.buffer.readline()==b"\r\n"
    req=json.loads(sys.stdin.buffer.read(size))
    method=req["method"]
    if method=="crash": os._exit(4)
    result=manifest if method=="handshake" else {"pid":os.getpid()}
    out=json.dumps({"jsonrpc":"2.0","id":req["id"],"result":result}).encode()
    sys.stdout.buffer.write(("Content-Length: %d\r\n\r\n"%len(out)).encode()+out)
    sys.stdout.buffer.flush()
`
	if err := os.WriteFile(filepath.Join(dir, "plugin"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	game := exec.Command(python, "-c", "import time;time.sleep(60)")
	if err := game.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = game.Process.Kill(); _ = game.Wait() }()
	game2 := exec.Command(python, "-c", "import time;time.sleep(60)")
	if err := game2.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = game2.Process.Kill(); _ = game2.Wait() }()
	h := NewHost(m, dir)
	defer h.Close()
	h.Contexts = func() []sdk.ServerContext { return []sdk.ServerContext{{ServerID: "one", TypeID: "fake"}} }
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var first struct {
		PID int `json:"pid"`
	}
	if err := h.Call(ctx, "echo", nil, &first); err != nil {
		t.Fatal(err)
	}
	if err := h.Call(ctx, "crash", nil, nil); err == nil {
		t.Fatal("crash accepted")
	}
	if game.Process.Signal(syscall.Signal(0)) != nil || game2.Process.Signal(syscall.Signal(0)) != nil {
		t.Fatal("game exited with plugin")
	}
	deadline := time.Now().Add(5 * time.Second)
	for !h.Available() && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	var second struct {
		PID int `json:"pid"`
	}
	if err := h.Call(ctx, "echo", nil, &second); err != nil {
		t.Fatal(err)
	}
	if first.PID == second.PID {
		t.Fatal("plugin not replaced")
	}
}
func mustJSON(v any) []byte { b, _ := json.Marshal(v); return b }

func TestHandshakeManifestComparisonNormalizesJSONDefaultsAndRejectsChanges(t *testing.T) {
	original := sdk.Manifest{SchemaVersion: sdk.SchemaVersion, ID: "fixture", Name: "Fixture", Version: "1.0.0", NaviServerRange: "*", ProtocolMajor: sdk.ProtocolMajor, Platforms: []sdk.Platform{{OS: runtime.GOOS, Arch: runtime.GOARCH}}, EntryPoint: "plugin", Types: []sdk.ServerType{{ID: "game", Configuration: sdk.Schema{Type: "object", Properties: map[string]sdk.Schema{"port": {Type: "integer", Default: 19132}}}}}, UI: []sdk.UIContribution{{ID: "page", Resources: []string{"ui/style.css"}}}}
	raw, err := json.Marshal(original)
	if err != nil {
		t.Fatal(err)
	}
	var decoded sdk.Manifest
	if err = json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	if !sameManifestDeclarations(original, decoded) {
		t.Fatal("JSON-equivalent numeric defaults rejected")
	}
	decoded.Platforms[0].MinVersion = "1.0.0"
	if sameManifestDeclarations(original, decoded) {
		t.Fatal("changed host platform declaration accepted")
	}
	decoded.Platforms[0] = original.Platforms[0]
	decoded.UI[0].Resources = []string{"ui/other.css"}
	if sameManifestDeclarations(original, decoded) {
		t.Fatal("changed resource declarations accepted")
	}

	// Per-platform release archives narrow manifest.json to a single target
	// platform while the binary's handshake reports all supported platforms.
	multiPlatform := original
	multiPlatform.Platforms = []sdk.Platform{
		{OS: "linux", Arch: "amd64", Distribution: "ubuntu", MinVersion: "22.04"},
		{OS: "windows", Arch: "amd64"},
	}
	packaged := original
	packaged.Platforms = []sdk.Platform{
		{OS: "linux", Arch: "amd64", Distribution: "ubuntu", MinVersion: "22.04"},
	}
	if !sameManifestDeclarations(multiPlatform, packaged) {
		t.Fatal("multi-platform binary handshake matching single-platform package rejected")
	}
	altered := multiPlatform
	altered.Platforms = []sdk.Platform{
		{OS: "linux", Arch: "amd64", Distribution: "ubuntu", MinVersion: "20.04"},
		{OS: "windows", Arch: "amd64"},
	}
	if sameManifestDeclarations(altered, packaged) {
		t.Fatal("altered target platform minVersion accepted")
	}
}
