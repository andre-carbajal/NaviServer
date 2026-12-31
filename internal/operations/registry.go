package operations

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sync"

	"naviserver/internal/logging"

	sdk "github.com/andre-carbajal/naviserver-plugin-sdk"
	"github.com/google/uuid"
)

var (
	ErrIdempotencyConflict    = errors.New("idempotency key was already used with a different request")
	ErrReconciliationRequired = errors.New("operation requires data reconciliation")
)

const unsupportedHostJobError = "This plugin cannot install or run servers on the current operating system or architecture. Check the plugin supported platforms. No automatic retry."

type Job struct {
	ID        string  `json:"id"`
	Kind      string  `json:"kind"`
	PluginID  string  `json:"pluginId"`
	ServerID  string  `json:"serverId,omitempty"`
	OwnerID   string  `json:"-"`
	State     string  `json:"state"`
	Progress  float64 `json:"progress"`
	Message   string  `json:"message"`
	ErrorCode string  `json:"errorCode,omitempty"`
	Error     string  `json:"error,omitempty"`
	Result    any     `json:"result,omitempty"`
	cancel    context.CancelFunc
}
type Registry struct {
	mu          sync.Mutex
	jobs        map[string]*Job
	idempotency map[string]idempotencyEntry
	ctx         context.Context
	cancel      context.CancelFunc
	persistence Persistence
}

type IdempotencyRecord struct {
	OwnerID, Kind, RequestID, Fingerprint, JobID string
}

type Persistence interface {
	LoadOperations() ([]Job, []IdempotencyRecord, error)
	SaveOperation(Job, *IdempotencyRecord) error
}

type idempotencyEntry struct {
	jobID       string
	fingerprint string
}

func New(ctx context.Context) *Registry {
	ctx, cancel := context.WithCancel(ctx)
	return &Registry{jobs: map[string]*Job{}, idempotency: map[string]idempotencyEntry{}, ctx: ctx, cancel: cancel}
}

func NewPersistent(ctx context.Context, persistence Persistence) (*Registry, error) {
	if persistence == nil {
		return nil, errors.New("operation persistence is required")
	}
	registry := New(ctx)
	registry.persistence = persistence
	jobs, idempotency, err := persistence.LoadOperations()
	if err != nil {
		return nil, err
	}
	for _, job := range jobs {
		if job.ID == "" {
			return nil, errors.New("invalid persisted operation")
		}
		if job.State == "running" {
			job.State = "interrupted"
			job.Message = "Operation was interrupted by daemon restart; inspect existing data before retrying"
			job.ErrorCode = "daemon_restarted"
			job.Error = "Operation interrupted; no automatic replay was performed"
			if err := persistence.SaveOperation(job, nil); err != nil {
				return nil, err
			}
			logging.Component("ops").Warn("marked operation interrupted after restart", "job", job.ID, "kind", job.Kind, "plugin", job.PluginID)
		}
		registry.jobs[job.ID] = &job
	}
	for _, entry := range idempotency {
		lookup := entry.OwnerID + "\x00" + entry.Kind + "\x00" + entry.RequestID
		registry.idempotency[lookup] = idempotencyEntry{jobID: entry.JobID, fingerprint: entry.Fingerprint}
	}
	return registry, nil
}

func (r *Registry) Close() { r.cancel() }
func (r *Registry) Start(kind, plugin, owner string, run func(context.Context, string) (any, error)) (*Job, error) {
	return r.start(kind, plugin, "", owner, run)
}
func (r *Registry) start(kind, plugin, serverID, owner string, run func(context.Context, string) (any, error)) (*Job, error) {
	r.mu.Lock()
	job, jobContext := r.startLocked(kind, plugin, serverID, owner)
	if err := r.persistLocked(job, nil); err != nil {
		delete(r.jobs, job.ID)
		job.cancel()
		r.mu.Unlock()
		return nil, fmt.Errorf("persist operation before start: %w", err)
	}
	copy := *job
	r.mu.Unlock()
	r.run(job, jobContext, run)
	return &copy, nil
}

func (r *Registry) StartIdempotent(kind, plugin, owner, key, fingerprint string, run func(context.Context, string) (any, error)) (*Job, error) {
	return r.startIdempotent(kind, plugin, "", owner, key, fingerprint, run)
}
func (r *Registry) StartIdempotentForServer(kind, plugin, serverID, owner, key, fingerprint string, run func(context.Context, string) (any, error)) (*Job, error) {
	return r.startIdempotent(kind, plugin, serverID, owner, key, fingerprint, run)
}
func (r *Registry) startIdempotent(kind, plugin, serverID, owner, key, fingerprint string, run func(context.Context, string) (any, error)) (*Job, error) {
	if key == "" || len(key) > 128 || fingerprint == "" {
		return nil, errors.New("invalid idempotency key or request fingerprint")
	}
	lookup := owner + "\x00" + kind + "\x00" + key
	r.mu.Lock()
	if entry, ok := r.idempotency[lookup]; ok {
		if entry.fingerprint != fingerprint {
			r.mu.Unlock()
			return nil, ErrIdempotencyConflict
		}
		job := r.jobs[entry.jobID]
		if job == nil {
			r.mu.Unlock()
			return nil, errors.New("idempotent operation outcome unavailable")
		}
		copy := *job
		r.mu.Unlock()
		return &copy, nil
	}
	job, jobContext := r.startLocked(kind, plugin, serverID, owner)
	entry := idempotencyEntry{jobID: job.ID, fingerprint: fingerprint}
	r.idempotency[lookup] = entry
	persistedKey := &IdempotencyRecord{OwnerID: owner, Kind: kind, RequestID: key, Fingerprint: fingerprint, JobID: job.ID}
	if err := r.persistLocked(job, persistedKey); err != nil {
		delete(r.jobs, job.ID)
		delete(r.idempotency, lookup)
		job.cancel()
		r.mu.Unlock()
		return nil, err
	}
	copy := *job
	r.mu.Unlock()
	r.run(job, jobContext, run)
	return &copy, nil
}

func (r *Registry) startLocked(kind, plugin, serverID, owner string) (*Job, context.Context) {
	job := &Job{ID: uuid.NewString(), Kind: kind, PluginID: plugin, ServerID: serverID, OwnerID: owner, State: "running"}
	ctx, cancel := context.WithCancel(r.ctx)
	job.cancel = cancel
	r.jobs[job.ID] = job
	return job, ctx
}

func (r *Registry) run(job *Job, ctx context.Context, run func(context.Context, string) (any, error)) {
	logging.Component("ops").Info("operation started", "job", job.ID, "kind", job.Kind, "plugin", job.PluginID, "server", job.ServerID)
	go func() {
		defer job.cancel()
		result, err := run(ctx, job.ID)
		r.mu.Lock()
		defer r.mu.Unlock()
		job.Result = result
		if err == nil {
			job.State = "succeeded"
			job.Progress = 100
			job.Message = "Operation completed"
			r.persistTerminalLocked(job)
			logging.Component("ops").Info("operation completed", "job", job.ID, "kind", job.Kind, "plugin", job.PluginID)
			return
		}
		logging.Component("ops").Error("operation failed", "job", job.ID, "kind", job.Kind, "plugin", job.PluginID, "error", err)
		job.Error = "Operation failed; inspect plugin availability and existing data before retrying"
		switch {
		case errors.Is(err, ErrReconciliationRequired):
			job.State = "failed"
			job.ErrorCode = "reconciliation_required"
		case errors.Is(err, sdk.ErrCancelUnacknowledged):
			job.State = "failed"
			job.ErrorCode = "reconciliation_required"
		case errors.Is(err, sdk.ErrDisconnected):
			job.State = "interrupted"
			job.ErrorCode = "plugin_disconnected"
		case errors.Is(err, context.Canceled):
			job.State = "cancelled"
			job.ErrorCode = "cancelled"
		case isUnsupportedHost(err):
			job.State = "failed"
			job.ErrorCode = "unsupported_host"
			job.Error = unsupportedHostJobError
		default:
			job.State = "failed"
			job.ErrorCode = "operation_failed"
		}
		r.persistTerminalLocked(job)
	}()
}

func isUnsupportedHost(err error) bool {
	var rpcError *sdk.RPCError
	return errors.As(err, &rpcError) && rpcError != nil && rpcError.Code == sdk.RPCCodeUnsupportedHost
}

func (r *Registry) persistTerminalLocked(job *Job) {
	if err := r.persistLocked(job, nil); err == nil {
		return
	} else {
		logging.Component("ops").Error("failed to persist terminal operation state", "job", job.ID, "state", job.State, "error", err)
	}
	job.State = "interrupted"
	job.ErrorCode = "reconciliation_required"
	job.Message = "Operation outcome could not be persisted; inspect existing data before retrying"
	job.Error = "Operation outcome is uncertain; reconciliation is required before retrying"
	job.Result = nil
	if err := r.persistLocked(job, nil); err != nil {
		logging.Component("ops").Error("failed to persist interrupted fallback state", "job", job.ID, "error", err)
	}
}

func (r *Registry) persistLocked(job *Job, key *IdempotencyRecord) error {
	if r.persistence == nil {
		return nil
	}
	copy := *job
	copy.cancel = nil
	return r.persistence.SaveOperation(copy, key)
}
func (r *Registry) Get(id string) (*Job, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	job, ok := r.jobs[id]
	if !ok {
		return nil, false
	}
	copy := *job
	return &copy, true
}
func (r *Registry) Cancel(id string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	job, ok := r.jobs[id]
	if !ok || job.State != "running" {
		return false
	}
	job.cancel()
	job.Message = "Cancellation requested; wait for operation reconciliation"
	_ = r.persistLocked(job, nil)
	return true
}
func (r *Registry) Progress(progress sdk.Progress) {
	r.mu.Lock()
	defer r.mu.Unlock()
	job := r.jobs[progress.OperationID]
	if job == nil || job.State != "running" {
		return
	}
	if math.IsNaN(progress.Percent) || math.IsInf(progress.Percent, 0) || progress.Percent < 0 || progress.Percent > 100 {
		return
	}
	job.Progress = progress.Percent
	switch job.Kind {
	case "plugin-install", "plugin-update":
		switch progress.Message {
		case "Downloading plugin", "Verifying plugin package", "Extracting plugin", "Starting plugin", "Updating plugin":
			job.Message = progress.Message
		default:
			if job.Kind == "plugin-update" {
				job.Message = "Updating plugin"
			} else {
				job.Message = "Installing plugin"
			}
		}
	case "server-version-update":
		job.Message = "Updating game server"
	default:
		job.Message = "Preparing server" /* Never forward arbitrary plugin text that may include secrets. */
	}
	_ = r.persistLocked(job, nil)
}
