package storage

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"naviserver/internal/operations"
)

func TestOperationJournalMarksInterruptedAndReusesIdempotencyAfterRestart(t *testing.T) {
	store, err := NewGormStore(filepath.Join(t.TempDir(), "operations.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	first, err := operations.NewPersistent(context.Background(), store)
	if err != nil {
		t.Fatal(err)
	}
	started, exited := make(chan struct{}), make(chan struct{})
	job, err := first.StartIdempotent("provision", "game-recipes", "owner", "request-1", "fingerprint-1", func(ctx context.Context, _ string) (any, error) {
		close(started)
		defer close(exited)
		<-ctx.Done()
		return nil, ctx.Err()
	})
	if err != nil {
		t.Fatal(err)
	}
	<-started
	restarted, err := operations.NewPersistent(context.Background(), store)
	if err != nil {
		t.Fatal(err)
	}
	recovered, ok := restarted.Get(job.ID)
	if !ok || recovered.State != "interrupted" || recovered.ErrorCode != "daemon_restarted" {
		t.Fatalf("running job was not recovered as interrupted: %#v", recovered)
	}
	reused, err := restarted.StartIdempotent("provision", "game-recipes", "owner", "request-1", "fingerprint-1", func(context.Context, string) (any, error) {
		t.Fatal("restart replayed an interrupted provisioning operation")
		return nil, nil
	})
	if err != nil || reused.ID != job.ID || reused.State != "interrupted" {
		t.Fatalf("same idempotency request did not return the interrupted job: %#v %v", reused, err)
	}
	if _, err := restarted.StartIdempotent("provision", "game-recipes", "owner", "request-1", "different", func(context.Context, string) (any, error) { return nil, nil }); !errors.Is(err, operations.ErrIdempotencyConflict) {
		t.Fatalf("changed request reused persisted idempotency key: %v", err)
	}
	first.Close()
	select {
	case <-exited:
	case <-time.After(time.Second):
		t.Fatal("original operation did not observe shutdown")
	}
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		finished, ok := first.Get(job.ID)
		if ok && finished.State != "running" {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("original operation did not persist its terminal state before database cleanup")
}
