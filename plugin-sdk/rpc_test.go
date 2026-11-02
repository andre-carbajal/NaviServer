package pluginsdk

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"
)

func TestOperationCancelAcknowledgementTimeoutIsThirtySeconds(t *testing.T) {
	if operationCancelAckTimeout != 30*time.Second {
		t.Fatalf("cancellation acknowledgement timeout = %s, want 30s", operationCancelAckTimeout)
	}
}

func TestRPCProgressCancellationAndCorrelation(t *testing.T) {
	cr, sw := io.Pipe()
	sr, cw := io.Pipe()
	defer cr.Close()
	defer sw.Close()
	defer sr.Close()
	defer cw.Close()
	progress := make(chan Progress, 1)
	c := NewClientWithNotifications(cr, cw, func(method string, p json.RawMessage) { var v Progress; _ = json.Unmarshal(p, &v); progress <- v })
	defer c.Close()
	go Serve(context.Background(), sr, sw, func(ctx context.Context, method string, p json.RawMessage) (any, error) {
		if method == "slow" {
			_ = ReportProgress(ctx, Progress{OperationID: "op", Percent: 1})
			<-ctx.Done()
			return nil, ctx.Err()
		}
		return map[string]string{"method": method}, nil
	})
	var out map[string]string
	if err := c.Call(context.Background(), "echo", nil, &out); err != nil || out["method"] != "echo" {
		t.Fatalf("%v %v", err, out)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := c.Call(ctx, "slow", map[string]string{"operationId": "op"}, nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	select {
	case <-progress:
	case <-time.After(time.Second):
		t.Fatal("no progress")
	}
}

func TestOperationCancellationWaitsForAcknowledgement(t *testing.T) {
	cr, sw := io.Pipe()
	sr, cw := io.Pipe()
	defer cr.Close()
	defer sw.Close()
	defer sr.Close()
	defer cw.Close()
	finished := make(chan struct{})
	progress := make(chan struct{}, 1)
	c := NewClientWithNotifications(cr, cw, func(method string, _ json.RawMessage) {
		if method == "progress" {
			progress <- struct{}{}
		}
	})
	defer c.Close()
	go Serve(context.Background(), sr, sw, func(ctx context.Context, method string, _ json.RawMessage) (any, error) {
		_ = ReportProgress(ctx, Progress{OperationID: "cancel-ack", Percent: 1})
		<-ctx.Done()
		close(finished)
		return nil, ctx.Err()
	})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- c.Call(ctx, "slow", map[string]string{"operationId": "cancel-ack"}, nil) }()
	select {
	case <-progress:
	case <-time.After(time.Second):
		t.Fatal("operation did not report progress")
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected acknowledged cancellation, got %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("cancellation did not finish")
	}
	select {
	case <-finished:
	default:
		t.Fatal("host returned before provider handler finished")
	}
}

func TestOperationCancellationWithoutAcknowledgementRequiresReconciliation(t *testing.T) {
	previousTimeout := operationCancelAckTimeout
	operationCancelAckTimeout = 10 * time.Millisecond
	defer func() { operationCancelAckTimeout = previousTimeout }()
	cr, sw := io.Pipe()
	sr, cw := io.Pipe()
	defer cr.Close()
	defer sw.Close()
	defer sr.Close()
	defer cw.Close()
	progress := make(chan struct{}, 1)
	release := make(chan struct{})
	finished := make(chan struct{})
	c := NewClientWithNotifications(cr, cw, func(method string, _ json.RawMessage) {
		if method == "progress" {
			progress <- struct{}{}
		}
	})
	defer c.Close()
	go Serve(context.Background(), sr, sw, func(ctx context.Context, method string, _ json.RawMessage) (any, error) {
		_ = ReportProgress(ctx, Progress{OperationID: "cancel-timeout", Percent: 1})
		<-ctx.Done()
		<-release
		close(finished)
		return nil, ctx.Err()
	})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- c.Call(ctx, "slow", map[string]string{"operationId": "cancel-timeout"}, nil) }()
	select {
	case <-progress:
	case <-time.After(time.Second):
		t.Fatal("operation did not report progress")
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, ErrCancelUnacknowledged) {
			t.Fatalf("expected unacknowledged cancellation, got %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("cancellation acknowledgement timeout did not fire")
	}
	close(release)
	select {
	case <-finished:
	case <-time.After(time.Second):
		t.Fatal("provider handler did not finish after release")
	}
}

func TestFrameRejectsOversizeAndDuplicate(t *testing.T) {
	for _, input := range []string{"Content-Length: 16777217\r\n\r\n", "Content-Length: 1\r\nContent-Length: 1\r\n\r\nx"} {
		if _, err := readFrame(bufio.NewReader(strings.NewReader(input))); err == nil {
			t.Fatal("accepted invalid frame")
		}
	}
}

func TestFrameRequiresHeaderTerminator(t *testing.T) {
	input := "Content-Length: 1\r\n" + strings.Repeat("X: value\r\n", 31) + "x"
	if _, err := readFrame(bufio.NewReader(strings.NewReader(input))); err == nil {
		t.Fatal("accepted frame without a blank line terminating its header")
	}
}

func TestDisconnectedNeverReplays(t *testing.T) {
	r, w := io.Pipe()
	c := NewClient(r, io.Discard)
	w.Close()
	select {
	case <-c.Done():
	case <-time.After(time.Second):
		t.Fatal("not disconnected")
	}
	if err := c.Call(context.Background(), "install", nil, nil); !errors.Is(err, ErrDisconnected) {
		t.Fatal(err)
	}
}
func TestSchemaDefaultsValidationRedaction(t *testing.T) {
	s := Schema{Type: "object", Properties: map[string]Schema{"port": {Type: "integer", Default: 19132}, "password": {Type: "string", Secret: true}}, Required: []string{"port"}}
	v := ApplyDefaults(s, map[string]any{"password": "sensitive"})
	if err := ValidateConfiguration(s, v); err != nil {
		t.Fatal(err)
	}
	if RedactConfiguration(s, v)["password"] != "[REDACTED]" {
		t.Fatal("secret leaked")
	}
	if got := RedactConfiguration(s, map[string]any{"undeclared": "hidden"}); len(got) != 0 {
		t.Fatalf("undeclared value leaked: %#v", got)
	}
	v["port"] = "bad"
	if ValidateConfiguration(s, v) == nil {
		t.Fatal("invalid integer accepted")
	}
}
func TestSemverRanges(t *testing.T) {
	for _, tt := range []struct {
		v, r string
		ok   bool
	}{{"1.2.3", ">=1.0.0 <2.0.0", true}, {"2.0.0", ">=1.0.0 <2.0.0", false}, {"1.0.0-beta.2", ">1.0.0-beta.1 <1.0.0", true}, {"1.2.3", "* >=1.0.0 <2.0.0", true}, {"1.2.3", ">=1.0.0 ||", false}, {"bad", "*", false}, {"999999999999999999999999.0.0", ">1.0.0", true}, {"1.0.0-999999999999999999999999", ">1.0.0-9", true}, {"1.0.0-rc.01", "*", false}, {"1.0.0-rc..1", "*", false}, {"1.0.0+build..1", "*", false}} {
		if VersionMatches(tt.v, tt.r) != tt.ok {
			t.Fatalf("%s %s", tt.v, tt.r)
		}
	}
}

func TestBidirectionalReverseCallsAndTypedErrors(t *testing.T) {
	cr, sw := io.Pipe()
	sr, cw := io.Pipe()
	defer cr.Close()
	defer sw.Close()
	defer sr.Close()
	defer cw.Close()
	host := NewClientWithHandler(cr, cw, func(ctx context.Context, method string, p json.RawMessage) (any, error) {
		switch method {
		case "core.ping":
			return "pong", nil
		default:
			return nil, &RPCError{Code: -32601, Message: "not exposed"}
		}
	}, nil)
	defer host.Close()
	go Serve(context.Background(), sr, sw, func(ctx context.Context, method string, p json.RawMessage) (any, error) {
		var reply string
		if method == "reverse" {
			if err := CallCore(ctx, "core.ping", nil, &reply); err != nil {
				return nil, err
			}
			return reply, nil
		}
		return nil, CallCore(ctx, "core.forbidden", nil, nil)
	})
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	var reply string
	if err := host.Call(ctx, "reverse", nil, &reply); err != nil || reply != "pong" {
		t.Fatalf("reverse call failed: %s %v", reply, err)
	}
	err := host.Call(ctx, "denied", nil, nil)
	var typed *RPCError
	if !errors.As(err, &typed) || typed.Code != -32601 {
		t.Fatalf("typed core error lost: %v", err)
	}
}

func TestWrappedRPCErrorCodeSurvivesTransport(t *testing.T) {
	if RPCCodeUnsupportedHost != -32001 {
		t.Fatalf("unsupported-host wire code changed: %d", RPCCodeUnsupportedHost)
	}
	cr, sw := io.Pipe()
	sr, cw := io.Pipe()
	defer cr.Close()
	defer sw.Close()
	defer sr.Close()
	defer cw.Close()
	host := NewClient(cr, cw)
	defer host.Close()
	go Serve(context.Background(), sr, sw, func(context.Context, string, json.RawMessage) (any, error) {
		return nil, fmt.Errorf("adapter context: %w", &RPCError{Code: RPCCodeUnsupportedHost, Message: "host unsupported"})
	})
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	err := host.Call(ctx, "provision.install", nil, nil)
	var typed *RPCError
	if !errors.As(err, &typed) || typed.Code != RPCCodeUnsupportedHost {
		t.Fatalf("wrapped typed RPC code did not survive transport: %v", err)
	}
}

func TestServeContextCancellationReturns(t *testing.T) {
	r, w := io.Pipe()
	defer r.Close()
	defer w.Close()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- Serve(ctx, r, io.Discard, func(context.Context, string, json.RawMessage) (any, error) { return nil, nil })
	}()
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("Serve blocked on canceled lifetime")
	}
}

func TestManifestRejectsPrivateResourcesAndUndeclaredOperations(t *testing.T) {
	base := Manifest{SchemaVersion: 1, ProtocolMajor: 1, ID: "test", Name: "Test", Version: "1.0.0", NaviServerRange: "*", EntryPoint: "plugin", Platforms: []Platform{{OS: "linux", Arch: "amd64"}}, Types: []ServerType{{ID: "game", Name: "Game", Configuration: Schema{Type: "object"}}}, Operations: []OperationDescriptor{{Method: "extension.echo", Scope: "server", Permission: "console"}}, UI: []UIContribution{{ID: "screen", Title: "Screen", Scope: "server", TypeID: "game", Path: "ui/page.html", Resources: []string{"ui/style.css"}, Operations: []string{"extension.echo"}}}}
	if err := ValidateManifest(base); err != nil {
		t.Fatal(err)
	}
	for _, resource := range []string{"plugin", "../escape", "ui/.secret", "manifest.json", "C:/file"} {
		m := base
		m.UI = append([]UIContribution{}, base.UI...)
		m.UI[0].Resources = []string{resource}
		if ValidateManifest(m) == nil {
			t.Fatalf("private/unsafe resource accepted %s", resource)
		}
	}
	m := base
	m.UI = append([]UIContribution{}, base.UI...)
	m.UI[0].Operations = []string{"execution.plan"}
	if ValidateManifest(m) == nil {
		t.Fatal("undeclared operation accepted")
	}
	m = base
	m.Operations = append(append([]OperationDescriptor{}, base.Operations...), base.Operations[0])
	if ValidateManifest(m) == nil {
		t.Fatal("duplicate operation accepted")
	}
}

func TestManifestAcceptsPluginConfigurationSchemaAndRejectsNonObject(t *testing.T) {
	manifest := Manifest{SchemaVersion: 1, ProtocolMajor: 1, ID: "test", Name: "Test", Version: "1.0.0", NaviServerRange: "*", EntryPoint: "plugin", Platforms: []Platform{{OS: "linux", Arch: "amd64"}}, Types: []ServerType{{ID: "game", Name: "Game", Configuration: Schema{Type: "object"}}}, PluginConfiguration: &Schema{Type: "object", Properties: map[string]Schema{"apiKey": {Type: "string", Secret: true}}}}
	if err := ValidateManifest(manifest); err != nil {
		t.Fatal(err)
	}
	manifest.PluginConfiguration.Type = "string"
	if err := ValidateManifest(manifest); err == nil {
		t.Fatal("non-object plugin configuration accepted")
	}
	manifest.PluginConfiguration = &Schema{Type: "object", Properties: map[string]Schema{"apiKey": {Type: "string", Secret: true, Default: "must-not-leak"}}}
	if err := ValidateManifest(manifest); err == nil {
		t.Fatal("secret schema default accepted")
	}
}
