package operations

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	sdk "github.com/andre-carbajal/NaviServer/plugin-sdk"
)

type failingPersistence struct{}

func (failingPersistence) LoadOperations() ([]Job, []IdempotencyRecord, error) {
	return nil, nil, nil
}
func (failingPersistence) SaveOperation(Job, *IdempotencyRecord) error {
	return errors.New("storage unavailable")
}

type failingTerminalPersistence struct {
	mu        sync.Mutex
	saves     int
	failOn    map[int]bool
	persisted Job
}

func (p *failingTerminalPersistence) LoadOperations() ([]Job, []IdempotencyRecord, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.persisted.ID == "" {
		return nil, nil, nil
	}
	return []Job{p.persisted}, nil, nil
}

func (p *failingTerminalPersistence) SaveOperation(job Job, _ *IdempotencyRecord) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.saves++
	if p.failOn[p.saves] {
		return errors.New("storage unavailable")
	}
	p.persisted = job
	return nil
}

func (p *failingTerminalPersistence) saved() (Job, int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.persisted, p.saves
}

func awaitJob(t *testing.T, r *Registry, id, state string) *Job {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		j, _ := r.Get(id)
		if j.State == state {
			return j
		}
		time.Sleep(time.Millisecond)
	}
	j, _ := r.Get(id)
	t.Fatalf("state %s want %s", j.State, state)
	return nil
}
func TestProgressCancellationAndSanitizedFailure(t *testing.T) {
	r := New(context.Background())
	defer r.Close()
	started := make(chan struct{})
	finish := make(chan struct{})
	j, err := r.Start("install", "plugin", "owner", func(ctx context.Context, id string) (any, error) {
		close(started)
		<-ctx.Done()
		<-finish
		return nil, ctx.Err()
	})
	if err != nil {
		t.Fatal(err)
	}
	<-started
	r.Progress(sdk.Progress{OperationID: j.ID, Percent: 42, Message: "password=secret"})
	observed, _ := r.Get(j.ID)
	raw, _ := json.Marshal(observed)
	if observed.Progress != 42 || strings.Contains(string(raw), "secret") || strings.Contains(string(raw), "owner") {
		t.Fatal(string(raw))
	}
	if !r.Cancel(j.ID) {
		t.Fatal("cancel rejected")
	}
	observed, _ = r.Get(j.ID)
	if observed.State != "running" {
		t.Fatal("cancel prematurely terminal")
	}
	close(finish)
	awaitJob(t, r, j.ID, "cancelled")
	if r.Cancel(j.ID) {
		t.Fatal("terminal cancelled again")
	}
}

func TestProgressAndCancellationStayScopedAcrossConcurrentProvisionAndUpdateJobs(t *testing.T) {
	r := New(context.Background())
	defer r.Close()
	type operation struct {
		name, serverID string
		percent        float64
		job            *Job
	}
	operations := []operation{
		{name: "install", percent: 17},
		{name: "import", percent: 53},
		{name: "update", serverID: "server-1", percent: 89},
	}
	release := make(chan struct{})
	var releaseOnce sync.Once
	finish := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(finish)
	started := make(chan string, len(operations))
	for i := range operations {
		op := &operations[i]
		run := func(ctx context.Context, id string) (any, error) {
			started <- id
			if op.name == "install" {
				<-ctx.Done()
				<-release
				return nil, ctx.Err()
			}
			<-release
			return op.name, nil
		}
		var err error
		if op.serverID != "" {
			op.job, err = r.StartForServer("server-version-update", "plugin", op.serverID, "owner", run)
		} else {
			op.job, err = r.Start("provision", "plugin", "owner", run)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	ids := map[string]bool{}
	for range operations {
		select {
		case id := <-started:
			ids[id] = true
		case <-time.After(time.Second):
			t.Fatal("concurrent operations did not all start")
		}
	}
	for i := len(operations) - 1; i >= 0; i-- {
		op := operations[i]
		if !ids[op.job.ID] {
			t.Fatalf("provider was not given operation ID %q", op.job.ID)
		}
		r.Progress(sdk.Progress{OperationID: op.job.ID, Percent: op.percent, Message: op.name})
	}
	if !r.Cancel(operations[0].job.ID) {
		t.Fatal("install cancellation was not scoped to its running job")
	}
	for _, op := range operations {
		got, ok := r.Get(op.job.ID)
		if !ok || got.Progress != op.percent {
			t.Fatalf("%s progress crossed operation IDs: got=%+v want=%v", op.name, got, op.percent)
		}
		if op.serverID != "" && got.ServerID != op.serverID {
			t.Fatalf("update lost server association: %+v", got)
		}
	}
	finish()
	for _, op := range operations {
		want := "succeeded"
		if op.name == "install" {
			want = "cancelled"
		}
		awaitJob(t, r, op.job.ID, want)
	}
}

func TestInterruptionFailureAndDaemonCancellation(t *testing.T) {
	r := New(context.Background())
	defer r.Close()
	unsupportedHost := &sdk.RPCError{Code: sdk.RPCCodeUnsupportedHost, Message: "unsupported host; PLUGIN_RAW_SECRET"}
	for _, tc := range []struct {
		name        string
		err         error
		state, code string
		wantError   string
	}{
		{name: "disconnect", err: sdk.ErrDisconnected, state: "interrupted", code: "plugin_disconnected"},
		{name: "generic failure", err: errors.New("token=secret"), state: "failed", code: "operation_failed"},
		{name: "wrapped unsupported host", err: fmt.Errorf("provider context: %w", unsupportedHost), state: "failed", code: "unsupported_host", wantError: unsupportedHostJobError},
		{name: "reconciliation takes precedence", err: errors.Join(ErrReconciliationRequired, unsupportedHost), state: "failed", code: "reconciliation_required"},
		{name: "disconnect takes precedence", err: errors.Join(sdk.ErrDisconnected, unsupportedHost), state: "interrupted", code: "plugin_disconnected"},
		{name: "cancel takes precedence", err: errors.Join(context.Canceled, unsupportedHost), state: "cancelled", code: "cancelled"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			j, err := r.Start("install", "plugin", "owner", func(context.Context, string) (any, error) { return nil, tc.err })
			if err != nil {
				t.Fatal(err)
			}
			done := awaitJob(t, r, j.ID, tc.state)
			if done.ErrorCode != tc.code || strings.Contains(done.Error, "secret") || strings.Contains(done.Error, "PLUGIN_RAW_SECRET") {
				t.Fatalf("unexpected job failure detail: %+v", done)
			}
			if tc.wantError != "" && done.Error != tc.wantError {
				t.Fatalf("unsupported-host guidance was not core-authored: %+v", done)
			}
			if tc.wantError == "" && done.Error == unsupportedHostJobError {
				t.Fatalf("unsupported-host error overrode higher-priority outcome %s: %+v", tc.code, done)
			}
		})
	}
	j, err := r.Start("install", "plugin", "owner", func(ctx context.Context, _ string) (any, error) { <-ctx.Done(); return nil, ctx.Err() })
	if err != nil {
		t.Fatal(err)
	}
	r.Close()
	awaitJob(t, r, j.ID, "cancelled")
}

func TestServerJobsRetainAssociationAndFlagReconciliationFailure(t *testing.T) {
	r := New(context.Background())
	defer r.Close()
	j, err := r.StartForServer("server-version-update", "minecraft-java", "server-1", "admin", func(context.Context, string) (any, error) {
		return map[string]bool{"restored": false}, ErrReconciliationRequired
	})
	if err != nil {
		t.Fatal(err)
	}
	done := awaitJob(t, r, j.ID, "failed")
	if done.ServerID != "server-1" || done.ErrorCode != "reconciliation_required" || done.Result == nil {
		t.Fatalf("reconciliation outcome lost: %+v", done)
	}
}

func TestUnacknowledgedCancellationRequiresReconciliation(t *testing.T) {
	r := New(context.Background())
	defer r.Close()
	j, err := r.Start("install", "minecraft-java", "admin", func(context.Context, string) (any, error) {
		return nil, sdk.ErrCancelUnacknowledged
	})
	if err != nil {
		t.Fatal(err)
	}
	done := awaitJob(t, r, j.ID, "failed")
	if done.ErrorCode != "reconciliation_required" {
		t.Fatalf("unacknowledged cancellation must require reconciliation: %+v", done)
	}
}

func TestProgressBoundsAndTerminalResult(t *testing.T) {
	r := New(context.Background())
	defer r.Close()
	gate := make(chan struct{})
	j, err := r.Start("install", "plugin", "owner", func(context.Context, string) (any, error) { <-gate; return "server", nil })
	if err != nil {
		t.Fatal(err)
	}
	r.Progress(sdk.Progress{OperationID: j.ID, Percent: 101})
	v, _ := r.Get(j.ID)
	if v.Progress != 0 {
		t.Fatal(v)
	}
	close(gate)
	v = awaitJob(t, r, j.ID, "succeeded")
	r.Progress(sdk.Progress{OperationID: j.ID, Percent: 9})
	v, _ = r.Get(j.ID)
	if v.Progress != 100 || v.Result != "server" {
		t.Fatal(v)
	}
}

func TestStartDoesNotRunBeforeOperationPersistence(t *testing.T) {
	r, err := NewPersistent(context.Background(), failingPersistence{})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	var started atomic.Bool
	job, err := r.Start("install", "plugin", "owner", func(context.Context, string) (any, error) {
		started.Store(true)
		return nil, nil
	})
	if err == nil || job != nil || started.Load() {
		t.Fatalf("operation ran without durable acceptance: job=%+v started=%v err=%v", job, started.Load(), err)
	}
}

func TestTerminalPersistenceFailureRequiresReconciliation(t *testing.T) {
	for _, tc := range []struct {
		name        string
		runErr      error
		failOn      map[int]bool
		restart     bool
		wantSaveNum int
	}{
		{name: "successful operation with transient terminal write failure", failOn: map[int]bool{2: true}, wantSaveNum: 3},
		{name: "failed terminal write remains interrupted across restart", runErr: errors.New("provider failed"), failOn: map[int]bool{2: true, 3: true}, restart: true, wantSaveNum: 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			persistence := &failingTerminalPersistence{failOn: tc.failOn}
			r, err := NewPersistent(context.Background(), persistence)
			if err != nil {
				t.Fatal(err)
			}
			defer r.Close()
			job, err := r.Start("install", "plugin", "owner", func(context.Context, string) (any, error) {
				return map[string]string{"serverId": "server-1"}, tc.runErr
			})
			if err != nil {
				t.Fatal(err)
			}

			done := awaitJob(t, r, job.ID, "interrupted")
			if done.ErrorCode != "reconciliation_required" || done.Result != nil {
				t.Fatalf("non-durable terminal outcome was reported as final: %+v", done)
			}
			stored, saves := persistence.saved()
			if tc.restart {
				if stored.State != "running" {
					t.Fatalf("failed persistence unexpectedly changed the durable record: %+v", stored)
				}
				r.Close()
				restarted, err := NewPersistent(context.Background(), persistence)
				if err != nil {
					t.Fatal(err)
				}
				defer restarted.Close()
				storedJob, ok := restarted.Get(job.ID)
				if !ok || storedJob.State != "interrupted" || storedJob.ErrorCode != "daemon_restarted" {
					t.Fatalf("uncertain operation was not reconciled on restart: %+v", storedJob)
				}
				stored, saves = persistence.saved()
			}
			wantStoredState, wantStoredCode := "interrupted", "reconciliation_required"
			if tc.restart {
				wantStoredCode = "daemon_restarted"
			}
			if saves != tc.wantSaveNum || stored.State != wantStoredState || stored.ErrorCode != wantStoredCode {
				t.Fatalf("reconciliation state was not durable: saves=%d job=%+v", saves, stored)
			}
		})
	}
}

func TestIdempotentStartReusesSamePayloadAndRejectsMutation(t *testing.T) {
	r := New(context.Background())
	defer r.Close()
	started := make(chan struct{})
	finish := make(chan struct{})
	calls := 0
	run := func(context.Context, string) (any, error) {
		calls++
		close(started)
		<-finish
		return "same result", nil
	}
	first, err := r.StartIdempotent("provision", "game-recipes", "admin", "request-1", "hash-1", run)
	if err != nil {
		t.Fatal(err)
	}
	<-started
	second, err := r.StartIdempotent("provision", "game-recipes", "admin", "request-1", "hash-1", func(context.Context, string) (any, error) {
		t.Fatal("duplicate request was executed")
		return nil, nil
	})
	if err != nil || second.ID != first.ID {
		t.Fatalf("same request did not reuse its operation: %#v, %v", second, err)
	}
	if _, err := r.StartIdempotent("provision", "game-recipes", "admin", "request-1", "different-hash", run); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("modified payload did not conflict: %v", err)
	}
	close(finish)
	awaitJob(t, r, first.ID, "succeeded")
	third, err := r.StartIdempotent("provision", "game-recipes", "admin", "request-1", "hash-1", run)
	if err != nil || third.ID != first.ID || calls != 1 {
		t.Fatalf("terminal retry repeated provisioning: calls=%d job=%#v err=%v", calls, third, err)
	}
}

func TestConcurrentIdempotentRequestsStartOnlyOneOperation(t *testing.T) {
	r := New(context.Background())
	defer r.Close()
	const requests = 16
	gate, release := make(chan struct{}), make(chan struct{})
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	started := make(chan string, requests)
	var calls atomic.Int32
	var group sync.WaitGroup
	results := make(chan *Job, requests)
	errorsOut := make(chan error, requests)
	for range requests {
		group.Add(1)
		go func() {
			defer group.Done()
			<-gate
			job, err := r.StartIdempotent("provision", "game-recipes", "owner", "same-request", "same-fingerprint", func(ctx context.Context, id string) (any, error) {
				calls.Add(1)
				started <- id
				<-release
				return nil, nil
			})
			results <- job
			errorsOut <- err
		}()
	}
	close(gate)
	group.Wait()
	close(results)
	close(errorsOut)
	jobID := ""
	for job := range results {
		if job == nil {
			t.Fatal("concurrent request returned no job")
		}
		if jobID != "" && job.ID != jobID {
			t.Fatalf("concurrent retries returned different IDs: %s != %s", job.ID, jobID)
		}
		jobID = job.ID
	}
	for err := range errorsOut {
		if err != nil {
			t.Fatal(err)
		}
	}
	select {
	case startedID := <-started:
		if startedID != jobID {
			t.Fatalf("same request started unexpected operation %s", startedID)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("idempotent operation did not start")
	}
	if calls.Load() != 1 {
		t.Fatalf("same request started %d operations", calls.Load())
	}
	close(release)
	awaitJob(t, r, jobID, "succeeded")
	if calls.Load() != 1 || len(started) != 0 {
		t.Fatalf("same request started %d operations (%d extra callbacks)", calls.Load(), len(started))
	}
}
