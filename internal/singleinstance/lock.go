// Package singleinstance enforces a single running NaviServer daemon per
// configuration directory using an OS kernel-held file lock.
package singleinstance

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
)

// ErrAlreadyRunning indicates another NaviServer process already holds the lock.
var ErrAlreadyRunning = errors.New("naviserver instance is already running")

const lockFileName = "naviserver.lock"

// Lock represents an exclusive OS lock held for the lifetime of the process.
type Lock struct {
	mu   sync.Mutex
	file *os.File
}

// Acquire takes a non-blocking exclusive lock inside dir, creating dir if needed.
func Acquire(dir string) (*Lock, error) {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, err
	}
	lockPath := filepath.Join(dir, lockFileName)
	file, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := tryLockFile(file); err != nil {
		_ = file.Close()
		return nil, err
	}
	return &Lock{file: file}, nil
}

// Release unlocks and closes the underlying file handle. It is safe to call
// multiple times; the lock file itself is kept on disk to prevent Unix inode
// unlink races.
func (l *Lock) Release() error {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file == nil {
		return nil
	}
	unlockErr := unlockFile(l.file)
	closeErr := l.file.Close()
	l.file = nil
	return errors.Join(unlockErr, closeErr)
}
