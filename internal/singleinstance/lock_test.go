package singleinstance

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestAcquireBlocksConcurrentLockUntilReleased(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "nested-config")
	first, err := Acquire(dir)
	if err != nil {
		t.Fatalf("first Acquire failed: %v", err)
	}
	defer func() { _ = first.Release() }()

	if _, err := Acquire(dir); !errors.Is(err, ErrAlreadyRunning) {
		t.Fatalf("second Acquire = %v, want ErrAlreadyRunning", err)
	}

	other, err := Acquire(t.TempDir())
	if err != nil {
		t.Fatalf("Acquire in independent directory failed: %v", err)
	}
	if err := other.Release(); err != nil {
		t.Fatalf("other Release failed: %v", err)
	}

	if err := first.Release(); err != nil {
		t.Fatalf("first Release failed: %v", err)
	}
	if err := first.Release(); err != nil {
		t.Fatalf("second Release should be idempotent, got: %v", err)
	}

	reacquired, err := Acquire(dir)
	if err != nil {
		t.Fatalf("re-Acquire after Release failed: %v", err)
	}
	if err := reacquired.Release(); err != nil {
		t.Fatalf("reacquired Release failed: %v", err)
	}
}
