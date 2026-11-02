package main_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	sdk "github.com/andre-carbajal/NaviServer/plugin-sdk"
	"naviserver/internal/plugins"
)

func TestHostFixtureFramingCorrelationAndReconnect(t *testing.T) {
	host, dir := newProtocolHost(t)
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	var firstGeneration int
	if err := host.Call(ctx, "pid", nil, &firstGeneration); err != nil {
		t.Fatal(err)
	}

	type response struct {
		value string
		err   error
	}
	responses := make(chan response, 2)
	go func() {
		var got string
		err := host.Call(ctx, "echo", map[string]any{"value": "slow", "delayMs": 250}, &got)
		responses <- response{got, err}
	}()
	waitForFixtureFile(t, filepath.Join(dir, "requests"), "slow\n")
	go func() {
		var got string
		err := host.Call(ctx, "echo", map[string]any{"value": "fast"}, &got)
		responses <- response{got, err}
	}()
	got := map[string]bool{}
	for range 2 {
		result := <-responses
		if result.err != nil {
			t.Fatal(result.err)
		}
		got[result.value] = true
	}
	if len(got) != 2 || !got["slow"] || !got["fast"] {
		t.Fatalf("responses were not correlated: %#v", got)
	}
	responseOrder, err := os.ReadFile(filepath.Join(dir, "responses"))
	if err != nil || strings.TrimSpace(string(responseOrder)) != "fast\nslow" {
		t.Fatalf("fixture did not complete out of order: %q %v", responseOrder, err)
	}
	if err := host.Call(ctx, "crash", nil, nil); err == nil {
		t.Fatal("crashed plugin call unexpectedly succeeded")
	}
	waitForFixtureFile(t, filepath.Join(dir, "launches"), "started\nstarted\n")
	var secondGeneration int
	if err := host.Call(ctx, "pid", nil, &secondGeneration); err != nil {
		t.Fatalf("call after reconnect: %v", err)
	}
	if firstGeneration != 1 || secondGeneration != 2 {
		t.Fatalf("plugin process was not replaced: generations %d/%d", firstGeneration, secondGeneration)
	}
	reconciliations, err := os.ReadFile(filepath.Join(dir, "reconciliations"))
	if err != nil || strings.Count(string(reconciliations), "existing") != 2 {
		t.Fatalf("context was not supplied on initial connection and reconnect: %q %v", reconciliations, err)
	}
}

func TestHostFixtureScopesCancellationAcrossProvisioningOperations(t *testing.T) {
	host, dir := newProtocolHost(t)
	progress := make(chan sdk.Progress, 3)
	host.Progress = func(value sdk.Progress) { progress <- value }
	type operation struct {
		id, method string
		cancel     context.CancelFunc
		done       chan error
	}
	operations := []operation{
		{id: "install-job", method: "provision.install"},
		{id: "import-job", method: "provision.import"},
		{id: "update-job", method: "provision.update"},
	}
	for i := range operations {
		op := &operations[i]
		ctx, cancel := context.WithCancel(context.Background())
		op.cancel = cancel
		op.done = make(chan error, 1)
		t.Cleanup(cancel)
		go func() {
			op.done <- host.CallOperation(ctx, op.method, map[string]string{"operationId": op.id, "kind": op.method}, nil)
		}()
	}
	seen := map[string]bool{}
	expectedMethods := map[string]string{}
	for _, op := range operations {
		expectedMethods[op.id] = op.method
	}
	for range operations {
		select {
		case event := <-progress:
			if event.Percent != 37 || expectedMethods[event.OperationID] != event.Message || seen[event.OperationID] {
				t.Fatalf("unexpected operation progress: %+v", event)
			}
			seen[event.OperationID] = true
		case <-time.After(5 * time.Second):
			t.Fatal("not all operations reported correlated progress")
		}
	}
	if len(seen) != len(operations) {
		t.Fatalf("operation progress was not isolated: %#v", seen)
	}
	awaitCancellation := func(op operation) {
		t.Helper()
		select {
		case err := <-op.done:
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("%s returned %v after cancellation", op.id, err)
			}
		case <-time.After(5 * time.Second):
			_ = host.Close()
			t.Fatalf("%s did not acknowledge cancellation", op.id)
		}
	}
	for i, op := range operations {
		op.cancel()
		awaitCancellation(op)
		waitForFixtureFile(t, filepath.Join(dir, "operation-cancellations"), op.id+"\n")
		var states map[string]bool
		if err := host.Call(context.Background(), "operation.status", nil, &states); err != nil {
			t.Fatal(err)
		}
		for j, candidate := range operations {
			wantCanceled := j <= i
			if states[candidate.id] != wantCanceled {
				t.Fatalf("cancelling %s produced operation states %#v", op.id, states)
			}
		}
		if i < len(operations)-1 && len(states) != len(operations) {
			t.Fatalf("provider lost operation contexts after cancellation: %#v", states)
		}
	}
}

func newProtocolHost(t *testing.T) (*plugins.Host, string) {
	t.Helper()
	_, source, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("test source path unavailable")
	}
	fixtureDir := filepath.Dir(source)
	dir := t.TempDir()
	entry := "fixture"
	if runtime.GOOS == "windows" {
		entry += ".exe"
	}
	build := exec.Command("go", "build", "-o", filepath.Join(dir, entry), ".")
	build.Dir = fixtureDir
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build portable plugin fixture: %v\n%s", err, output)
	}
	manifest := sdk.Manifest{
		SchemaVersion: 1, ID: "portable-fixture", Name: "Portable fixture", Version: "1.0.0",
		NaviServerRange: "*", ProtocolMajor: sdk.ProtocolMajor,
		Platforms: []sdk.Platform{{OS: runtime.GOOS, Arch: runtime.GOARCH}}, EntryPoint: entry,
		Types: []sdk.ServerType{{ID: "fixture-game", Name: "Fixture game", Configuration: sdk.Schema{Type: "object"}}},
		Operations: []sdk.OperationDescriptor{
			{Method: "provision.install", Scope: "create", Permission: "admin"},
			{Method: "provision.import", Scope: "create", Permission: "admin"},
			{Method: "provision.update", Scope: "server", Permission: "power"},
		},
	}
	manifestJSON, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), manifestJSON, 0600); err != nil {
		t.Fatal(err)
	}
	host := plugins.NewHost(manifest, dir)
	host.HandshakeTimeout = 5 * time.Second
	host.ReconnectMin = 10 * time.Millisecond
	host.ReconnectMax = 50 * time.Millisecond
	host.Contexts = func() []sdk.ServerContext {
		return []sdk.ServerContext{{ServerID: "existing", TypeID: "fixture-game"}}
	}
	t.Cleanup(func() {
		if err := host.Close(); err != nil {
			t.Errorf("close fixture host: %v", err)
		}
	})
	return host, dir
}

func waitForFixtureFile(t *testing.T, path, want string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		b, _ := os.ReadFile(path)
		if strings.Contains(string(b), want) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("fixture file %s did not contain %q", path, want)
}
