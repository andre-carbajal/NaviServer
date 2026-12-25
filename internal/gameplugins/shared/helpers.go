// Package shared provides common utilities shared by built-in game plugin adapters.
package shared

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"

	sdk "github.com/andre-carbajal/NaviServer/plugin-sdk"
)

// ReportProgress forwards a progress update for the active operation when an OperationID is present.
func ReportProgress(ctx context.Context, c sdk.ServerContext, percent float64, message string) {
	if c.OperationID != "" {
		_ = sdk.ReportProgress(ctx, sdk.Progress{OperationID: c.OperationID, Percent: percent, Message: message})
	}
}

// EntryPoint returns the platform-specific executable filename for a game plugin binary.
func EntryPoint(baseName string) string {
	if runtime.GOOS == "windows" {
		return baseName + ".exe"
	}
	return baseName
}

// PrepareRestore validates the common restore preconditions (the server must be stopped)
// before invoking the adapter-specific restore preparation logic.
func PrepareRestore(r sdk.RestoreContext, fn func(sdk.RestoreContext) (sdk.ProvisionResult, error)) (sdk.ProvisionResult, error) {
	if r.Status != "STOPPED" {
		return sdk.ProvisionResult{}, errors.New("server must be stopped to prepare restore")
	}
	return fn(r)
}

// CopyDirOptions configures CopyDir behavior.
type CopyDirOptions struct {
	// Skip optionally filters entries by their slash-normalized relative path.
	// Returning true skips a file or the entire subtree for a directory.
	Skip func(rel string, d os.DirEntry) bool
	// SymlinkErr is returned when a symlink is encountered. If nil, a default error is returned.
	SymlinkErr error
	// EnsureParentDir creates parent directories before writing files (useful when merging into a target tree).
	EnsureParentDir bool
}

// CopyDir recursively copies files and directories from src into dst, rejecting symlinks
// and honoring context cancellation.
func CopyDir(ctx context.Context, src, dst string, opts CopyDirOptions) error {
	symlinkErr := opts.SymlinkErr
	if symlinkErr == nil {
		symlinkErr = errors.New("symlinks are not supported")
	}
	return filepath.WalkDir(src, func(path string, d os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if e = ctx.Err(); e != nil {
			return e
		}
		rel, e := filepath.Rel(src, path)
		if e != nil || rel == "." {
			return e
		}
		if opts.Skip != nil && opts.Skip(filepath.ToSlash(rel), d) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return symlinkErr
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0700)
		}
		if opts.EnsureParentDir {
			if e = os.MkdirAll(filepath.Dir(target), 0700); e != nil {
				return e
			}
		}
		info, e := d.Info()
		if e != nil {
			return e
		}
		in, e := os.Open(path)
		if e != nil {
			return e
		}
		defer in.Close()
		out, e := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, info.Mode().Perm())
		if e != nil {
			return e
		}
		_, e = io.Copy(out, in)
		closeErr := out.Close()
		if e != nil {
			return e
		}
		return closeErr
	})
}
