package plugins

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	sdk "github.com/andre-carbajal/naviserver-plugin-sdk"
	"io"
	"naviserver/internal/logging"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"time"
)

// Host supervises only the plugin process. Games are never children of this host.
type Host struct {
	StopTimeout      time.Duration
	HandshakeTimeout time.Duration
	RequestTimeout   time.Duration
	ReconnectMin     time.Duration
	ReconnectMax     time.Duration
	Diagnostics      io.Writer
	Manifest         sdk.Manifest
	Directory        string
	Contexts         func() []sdk.ServerContext
	Progress         func(sdk.Progress)
	CoreService      sdk.Handler
	CoreMethods      []string
	mu               sync.Mutex
	startMu          sync.Mutex
	client           *sdk.Client
	cmd              *exec.Cmd
	processDone      chan struct{}
	lifetime         context.Context
	cancel           context.CancelFunc
	closed           bool
	reconnecting     bool
}

func NewHost(manifest sdk.Manifest, directory string) *Host {
	ctx, cancel := context.WithCancel(context.Background())
	return &Host{Manifest: manifest, Directory: directory, lifetime: ctx, cancel: cancel, HandshakeTimeout: 10 * time.Second, RequestTimeout: 30 * time.Second, ReconnectMin: time.Second, ReconnectMax: 30 * time.Second, Diagnostics: logging.PluginStderrWriter(manifest.ID), StopTimeout: 5 * time.Second}
}

// Compare the wire representation, not Go interface concrete types: declarative
// defaults authored as int become float64 after JSON decoding.
// Release packages narrow manifest.json's platforms list to the single target
// archive while the compiled plugin binary reports all platforms it supports,
// so every platform declared in expected must appear identically in actual.
func sameManifestDeclarations(actual, expected sdk.Manifest) bool {
	if !containsAllPlatforms(actual.Platforms, expected.Platforms) {
		return false
	}
	actual.Platforms = nil
	expected.Platforms = nil
	left, err := json.Marshal(actual)
	if err != nil {
		return false
	}
	right, err := json.Marshal(expected)
	if err != nil {
		return false
	}
	return bytes.Equal(left, right)
}

func containsAllPlatforms(actual, expected []sdk.Platform) bool {
	if len(expected) == 0 {
		return len(actual) == 0
	}
	for _, want := range expected {
		if !slices.Contains(actual, want) {
			return false
		}
	}
	return true
}
func (h *Host) Available() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.client == nil || h.closed {
		return false
	}
	select {
	case <-h.client.Done():
		return false
	default:
		return true
	}
}
func (h *Host) start(ctx context.Context) (*sdk.Client, error) {
	h.startMu.Lock()
	defer h.startMu.Unlock()
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return nil, errors.New("plugin host closed")
	}
	if c := h.client; c != nil {
		select {
		case <-c.Done():
		default:
			h.mu.Unlock()
			return c, nil
		}
	}
	h.mu.Unlock()
	if err := sdk.ValidateManifest(h.Manifest); err != nil {
		return nil, err
	}
	if !sdk.SupportsPlatform(h.Manifest, runtime.GOOS, runtime.GOARCH) {
		return nil, errors.New("plugin does not support host platform")
	}
	// Entrypoints cannot escape their package through symlinks.
	root, err := filepath.EvalSymlinks(h.Directory)
	if err != nil {
		return nil, err
	}
	entry, err := filepath.EvalSymlinks(filepath.Join(root, filepath.FromSlash(h.Manifest.EntryPoint)))
	if err != nil {
		return nil, err
	}
	rel, err := filepath.Rel(root, entry)
	if err != nil || rel == ".." || len(rel) >= 3 && rel[:3] == ".."+string(filepath.Separator) {
		return nil, errors.New("plugin entrypoint escapes package")
	}
	cmd := exec.CommandContext(h.lifetime, entry)
	cmd.Dir = root
	configurePluginCommand(cmd, h.Diagnostics)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		stdin.Close()
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		stdin.Close()
		stdout.Close()
		return nil, err
	}
	c := sdk.NewClientWithHandler(stdout, stdin, func(ctx context.Context, method string, params json.RawMessage) (any, error) {
		switch method {
		case "core.ping":
			return map[string]bool{"alive": true}, nil
		case "core.contexts":
			if h.Contexts == nil {
				return []sdk.ServerContext{}, nil
			}
			return h.Contexts(), nil
		default:
			if h.CoreService != nil {
				if slices.Contains(h.CoreMethods, method) {
					return h.CoreService(ctx, method, params)
				}
			}
			return nil, &sdk.RPCError{Code: -32601, Message: "core service not available"}
		}
	}, func(method string, p json.RawMessage) {
		if method == "progress" && h.Progress != nil {
			var progress sdk.Progress
			if json.Unmarshal(p, &progress) == nil {
				h.Progress(progress)
			}
		}
	})
	handshakeCtx, cancel := context.WithTimeout(ctx, h.HandshakeTimeout)
	defer cancel()
	var identity sdk.Manifest
	err = c.Call(handshakeCtx, "handshake", map[string]int{"protocolMajor": sdk.ProtocolMajor}, &identity)
	if err == nil {
		err = sdk.ValidateManifest(identity)
	}
	if err == nil && !sdk.SupportsPlatform(identity, runtime.GOOS, runtime.GOARCH) {
		err = errors.New("handshake does not support host platform")
	}
	if err == nil {
		if identity.ID != h.Manifest.ID || identity.Version != h.Manifest.Version || identity.ProtocolMajor != sdk.ProtocolMajor || !sameManifestDeclarations(identity, h.Manifest) {
			err = errors.New("plugin handshake identity/capability mismatch")
		}
	}
	if err == nil && h.Contexts != nil {
		err = c.Call(handshakeCtx, "reconcile", h.Contexts(), nil)
	}
	if err != nil {
		logging.Component("plugin").Error("plugin handshake failed", "plugin", h.Manifest.ID, "version", h.Manifest.Version, "error", err)
		_ = c.Close()
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		_ = stdin.Close()
		return nil, fmt.Errorf("plugin handshake: %w", err)
	}
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		_ = c.Close()
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return nil, errors.New("host closed")
	}
	h.client = c
	h.cmd = cmd
	done := make(chan struct{})
	h.processDone = done
	h.mu.Unlock()
	logging.Component("plugin").Info("plugin loaded", "plugin", h.Manifest.ID, "version", h.Manifest.Version)
	go func() {
		waitErr := cmd.Wait()
		close(done)
		_ = stdin.Close()
		_ = c.Close()
		h.mu.Lock()
		if h.client == c {
			h.client = nil
			h.cmd = nil
		}
		closed := h.closed
		h.mu.Unlock()
		if !closed {
			logging.Component("plugin").Warn("plugin process exited unexpectedly; scheduling reconnect", "plugin", h.Manifest.ID, "error", waitErr)
			h.reconnect()
		}
	}()
	return c, nil
}
func (h *Host) reconnect() {
	h.mu.Lock()
	if h.closed || h.reconnecting {
		h.mu.Unlock()
		return
	}
	h.reconnecting = true
	h.mu.Unlock()
	go func() {
		defer func() { h.mu.Lock(); h.reconnecting = false; h.mu.Unlock() }()
		delay := h.ReconnectMin
		for {
			timer := time.NewTimer(delay)
			select {
			case <-h.lifetime.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
			ctx, cancel := context.WithTimeout(h.lifetime, h.HandshakeTimeout)
			_, err := h.start(ctx)
			cancel()
			if err == nil {
				logging.Component("plugin").Info("plugin reconnected", "plugin", h.Manifest.ID)
				return
			}
			logging.Component("plugin").Warn("plugin reconnect attempt failed", "plugin", h.Manifest.ID, "retry_in", delay, "error", err)
			delay *= 2
			if delay > h.ReconnectMax {
				delay = h.ReconnectMax
			}
		}
	}()
}
func (h *Host) Call(ctx context.Context, method string, input, result any) error {
	c, err := h.start(ctx)
	if err != nil {
		return err
	}
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, h.RequestTimeout)
		defer cancel()
	}
	return c.Call(ctx, method, input, result)
}

// CallOperation is an explicitly identified long-running job. Cancellation is controlled by its owner, not the ordinary request timeout.
func (h *Host) CallOperation(ctx context.Context, method string, input, result any) error {
	c, err := h.start(ctx)
	if err != nil {
		return err
	}
	return c.Call(ctx, method, input, result)
}

// PrepareOnlineBackup invokes the optional plugin hook to quiesce a running server before archiving.
// Returns (result, false, nil) if the plugin does not implement the hook.
func (h *Host) PrepareOnlineBackup(ctx context.Context, srvCtx sdk.ServerContext) (sdk.OnlineBackupHookResult, bool, error) {
	return h.callOptionalOnlineBackupHook(ctx, sdk.MethodPrepareOnlineBackup, srvCtx)
}

// FinalizeOnlineBackup invokes the optional plugin hook to resume a running server after archiving.
// Returns (result, false, nil) if the plugin does not implement the hook.
func (h *Host) FinalizeOnlineBackup(ctx context.Context, srvCtx sdk.ServerContext) (sdk.OnlineBackupHookResult, bool, error) {
	return h.callOptionalOnlineBackupHook(ctx, sdk.MethodFinalizeOnlineBackup, srvCtx)
}

func (h *Host) callOptionalOnlineBackupHook(ctx context.Context, method string, srvCtx sdk.ServerContext) (sdk.OnlineBackupHookResult, bool, error) {
	var result sdk.OnlineBackupHookResult
	err := h.Call(ctx, method, srvCtx, &result)
	if err != nil {
		var rpcErr *sdk.RPCError
		if errors.As(err, &rpcErr) && rpcErr.Code == -32601 {
			return sdk.OnlineBackupHookResult{}, false, nil
		}
		if err.Error() != "" && (bytes.Contains([]byte(err.Error()), []byte("unsupported method")) || bytes.Contains([]byte(err.Error()), []byte("method not found"))) {
			return sdk.OnlineBackupHookResult{}, false, nil
		}
		return sdk.OnlineBackupHookResult{}, false, err
	}
	return result, result.Handled || len(result.Commands) > 0, nil
}
func (h *Host) Close() error {
	h.cancel() // Also interrupts a startup/handshake before acquiring its mutex.
	h.startMu.Lock()
	defer h.startMu.Unlock()
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return nil
	}
	h.closed = true
	c, cmd, done := h.client, h.cmd, h.processDone
	h.client = nil
	h.mu.Unlock()
	if c != nil {
		_ = c.Close()
	}
	var killErr error
	if cmd != nil && cmd.Process != nil {
		if err := cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
			killErr = err
		}
	}
	if done != nil {
		timeout := h.StopTimeout
		if timeout <= 0 {
			timeout = 5 * time.Second
		}
		timer := time.NewTimer(timeout)
		defer timer.Stop()
		select {
		case <-done:
			return nil
		case <-timer.C:
			if killErr != nil {
				return killErr
			}
			return errors.New("plugin shutdown timed out; process not reaped")
		}
	}
	return killErr
}
