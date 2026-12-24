package sftp

import (
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"naviserver/internal/audit"

	pkgsftp "github.com/pkg/sftp"
)

type sessionMeta struct {
	UserID   string
	Username string
	ServerID string
	RemoteIP string
	CanWrite bool
}

type FSHandler struct {
	rootDir string
	meta    sessionMeta
	audit   *audit.Logger
}

func NewFSHandler(serverRoot string, meta sessionMeta, auditLogger *audit.Logger) (*FSHandler, error) {
	absRoot, err := filepath.Abs(serverRoot)
	if err != nil {
		return nil, err
	}
	resolvedRoot, err := filepath.EvalSymlinks(absRoot)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(resolvedRoot)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, errors.New("server root is not a directory")
	}
	return &FSHandler{
		rootDir: filepath.Clean(resolvedRoot),
		meta:    meta,
		audit:   auditLogger,
	}, nil
}

func (h *FSHandler) Handlers() pkgsftp.Handlers {
	return pkgsftp.Handlers{
		FileGet:  h,
		FilePut:  h,
		FileCmd:  h,
		FileList: h,
	}
}

func (h *FSHandler) recordAudit(action, resourceType, resourceID string, metadata map[string]any) {
	if h.audit == nil {
		return
	}
	h.audit.RecordWithActor(
		h.meta.UserID,
		h.meta.Username,
		h.meta.RemoteIP,
		action,
		resourceType,
		resourceID,
		h.meta.ServerID,
		metadata,
	)
}

func isWithinRoot(rootDir, target string) bool {
	cleanRoot := filepath.Clean(rootDir)
	cleanTarget := filepath.Clean(target)
	if cleanTarget == cleanRoot {
		return true
	}
	prefix := cleanRoot
	if !strings.HasSuffix(prefix, string(os.PathSeparator)) {
		prefix += string(os.PathSeparator)
	}
	return strings.HasPrefix(cleanTarget, prefix)
}

// resolvePath strictly maps a virtual SFTP path to a real path inside h.rootDir.
// It rejects null bytes, any traversal attempting to escape above "/", and any
// symlink (on the target or any ancestor) resolving outside h.rootDir.
func (h *FSHandler) resolvePath(virtualPath string, allowMissingLeaf bool) (string, error) {
	if strings.IndexByte(virtualPath, 0) >= 0 {
		return "", pkgsftp.ErrSSHFxPermissionDenied
	}

	normalized := strings.ReplaceAll(virtualPath, `\`, "/")

	// Walk raw segments to catch explicit attempts to escape above virtual root "/".
	depth := 0
	for seg := range strings.SplitSeq(normalized, "/") {
		switch seg {
		case "", ".":
			continue
		case "..":
			depth--
			if depth < 0 {
				return "", pkgsftp.ErrSSHFxPermissionDenied
			}
		default:
			depth++
		}
	}

	cleanedVirtual := path.Clean("/" + normalized)
	rel := strings.TrimPrefix(cleanedVirtual, "/")
	candidate := h.rootDir
	if rel != "" && rel != "." {
		candidate = filepath.Join(h.rootDir, filepath.FromSlash(rel))
	}
	candidate = filepath.Clean(candidate)
	if !isWithinRoot(h.rootDir, candidate) {
		return "", pkgsftp.ErrSSHFxPermissionDenied
	}

	// If the target itself exists (including symlinks via Lstat), resolve symlinks and verify containment.
	if _, err := os.Lstat(candidate); err == nil {
		resolved, evalErr := filepath.EvalSymlinks(candidate)
		if evalErr != nil {
			// Broken symlink or unreadable intermediate link: deny access.
			return "", pkgsftp.ErrSSHFxPermissionDenied
		}
		if !isWithinRoot(h.rootDir, resolved) {
			return "", pkgsftp.ErrSSHFxPermissionDenied
		}
		return filepath.Clean(resolved), nil
	} else if !os.IsNotExist(err) {
		return "", mapOSError(err)
	}

	if !allowMissingLeaf {
		return "", pkgsftp.ErrSSHFxNoSuchFile
	}

	// Target does not exist yet: walk up to the nearest existing ancestor, resolve its symlinks,
	// verify it stays inside h.rootDir, then re-attach the missing tail components.
	var missingTail []string
	cur := candidate
	for {
		if cur == h.rootDir {
			break
		}
		if _, err := os.Lstat(cur); err == nil {
			break
		} else if !os.IsNotExist(err) {
			return "", mapOSError(err)
		}
		missingTail = append([]string{filepath.Base(cur)}, missingTail...)
		parent := filepath.Dir(cur)
		if parent == cur {
			return "", pkgsftp.ErrSSHFxPermissionDenied
		}
		cur = parent
	}

	resolvedAncestor, err := filepath.EvalSymlinks(cur)
	if err != nil {
		return "", pkgsftp.ErrSSHFxPermissionDenied
	}
	if !isWithinRoot(h.rootDir, resolvedAncestor) {
		return "", pkgsftp.ErrSSHFxPermissionDenied
	}

	finalPath := resolvedAncestor
	for _, comp := range missingTail {
		finalPath = filepath.Join(finalPath, comp)
	}
	finalPath = filepath.Clean(finalPath)
	if !isWithinRoot(h.rootDir, finalPath) {
		return "", pkgsftp.ErrSSHFxPermissionDenied
	}
	return finalPath, nil
}

func mapOSError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pkgsftp.ErrSSHFxPermissionDenied) ||
		errors.Is(err, pkgsftp.ErrSSHFxNoSuchFile) ||
		errors.Is(err, pkgsftp.ErrSSHFxOpUnsupported) ||
		errors.Is(err, pkgsftp.ErrSSHFxFailure) {
		return err
	}
	if os.IsNotExist(err) {
		return pkgsftp.ErrSSHFxNoSuchFile
	}
	if os.IsPermission(err) {
		return pkgsftp.ErrSSHFxPermissionDenied
	}
	return err
}

func (h *FSHandler) Fileread(r *pkgsftp.Request) (io.ReaderAt, error) {
	realPath, err := h.resolvePath(r.Filepath, false)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(realPath)
	if err != nil {
		return nil, mapOSError(err)
	}
	if info.IsDir() {
		return nil, pkgsftp.ErrSSHFxFailure
	}
	f, err := os.Open(realPath)
	if err != nil {
		return nil, mapOSError(err)
	}
	return f, nil
}

func (h *FSHandler) Filewrite(r *pkgsftp.Request) (io.WriterAt, error) {
	if !h.meta.CanWrite {
		return nil, pkgsftp.ErrSSHFxPermissionDenied
	}
	realPath, err := h.resolvePath(r.Filepath, true)
	if err != nil {
		return nil, err
	}
	if realPath == h.rootDir {
		return nil, pkgsftp.ErrSSHFxPermissionDenied
	}

	pflags := r.Pflags()
	flags := os.O_WRONLY
	if pflags.Creat {
		flags |= os.O_CREATE
	}
	if pflags.Trunc {
		flags |= os.O_TRUNC
	}
	if pflags.Excl {
		flags |= os.O_EXCL
	}
	// Note: do not set os.O_APPEND because pkg/sftp writes via WriteAt(data, offset).
	if !pflags.Creat && !pflags.Trunc && !pflags.Append {
		flags |= os.O_CREATE | os.O_TRUNC
	}

	f, err := os.OpenFile(realPath, flags, 0o644)
	if err != nil {
		return nil, mapOSError(err)
	}

	h.recordAudit("sftp.file_write", "file", r.Filepath, map[string]any{
		"path": r.Filepath,
	})
	return f, nil
}

func (h *FSHandler) Filecmd(r *pkgsftp.Request) error {
	if !h.meta.CanWrite {
		return pkgsftp.ErrSSHFxPermissionDenied
	}

	switch r.Method {
	case "Setstat":
		realPath, err := h.resolvePath(r.Filepath, false)
		if err != nil {
			return err
		}
		flags := r.AttrFlags()
		attrs := r.Attributes()
		if flags.Size {
			if err := os.Truncate(realPath, int64(attrs.Size)); err != nil {
				return mapOSError(err)
			}
		}
		if flags.Permissions {
			if err := os.Chmod(realPath, attrs.FileMode().Perm()); err != nil {
				return mapOSError(err)
			}
		}
		if flags.Acmodtime {
			atime := time.Unix(int64(attrs.Atime), 0)
			mtime := time.Unix(int64(attrs.Mtime), 0)
			if err := os.Chtimes(realPath, atime, mtime); err != nil {
				return mapOSError(err)
			}
		}
		return nil

	case "Rename":
		srcPath, err := h.resolvePath(r.Filepath, false)
		if err != nil {
			return err
		}
		if srcPath == h.rootDir {
			return pkgsftp.ErrSSHFxPermissionDenied
		}
		dstPath, err := h.resolvePath(r.Target, true)
		if err != nil {
			return err
		}
		if dstPath == h.rootDir {
			return pkgsftp.ErrSSHFxPermissionDenied
		}
		if err := os.Rename(srcPath, dstPath); err != nil {
			return mapOSError(err)
		}
		h.recordAudit("sftp.file_rename", "file", r.Filepath, map[string]any{
			"from": r.Filepath,
			"to":   r.Target,
		})
		return nil

	case "Rmdir", "Remove":
		realPath, err := h.resolvePath(r.Filepath, false)
		if err != nil {
			return err
		}
		if realPath == h.rootDir {
			return pkgsftp.ErrSSHFxPermissionDenied
		}
		if err := os.Remove(realPath); err != nil {
			return mapOSError(err)
		}
		h.recordAudit("sftp.file_delete", "file", r.Filepath, map[string]any{
			"path":   r.Filepath,
			"method": r.Method,
		})
		return nil

	case "Mkdir":
		realPath, err := h.resolvePath(r.Filepath, true)
		if err != nil {
			return err
		}
		if realPath == h.rootDir {
			return pkgsftp.ErrSSHFxPermissionDenied
		}
		if err := os.Mkdir(realPath, 0o755); err != nil {
			return mapOSError(err)
		}
		h.recordAudit("sftp.file_write", "directory", r.Filepath, map[string]any{
			"path":  r.Filepath,
			"mkdir": true,
		})
		return nil

	case "Symlink":
		return pkgsftp.ErrSSHFxPermissionDenied

	default:
		return pkgsftp.ErrSSHFxOpUnsupported
	}
}

func (h *FSHandler) Filelist(r *pkgsftp.Request) (pkgsftp.ListerAt, error) {
	switch r.Method {
	case "List":
		realPath, err := h.resolvePath(r.Filepath, false)
		if err != nil {
			return nil, err
		}
		entries, err := os.ReadDir(realPath)
		if err != nil {
			return nil, mapOSError(err)
		}
		infos := make([]os.FileInfo, 0, len(entries))
		for _, entry := range entries {
			entryFull := filepath.Join(realPath, entry.Name())
			// Skip symlinks pointing outside the server root.
			if entry.Type()&os.ModeSymlink != 0 {
				resolved, evalErr := filepath.EvalSymlinks(entryFull)
				if evalErr != nil || !isWithinRoot(h.rootDir, resolved) {
					continue
				}
			}
			info, infoErr := entry.Info()
			if infoErr != nil {
				continue
			}
			infos = append(infos, info)
		}
		return listerAt(infos), nil

	case "Stat":
		realPath, err := h.resolvePath(r.Filepath, false)
		if err != nil {
			return nil, err
		}
		info, err := os.Stat(realPath)
		if err != nil {
			return nil, mapOSError(err)
		}
		return listerAt([]os.FileInfo{info}), nil

	case "Readlink":
		return nil, pkgsftp.ErrSSHFxPermissionDenied

	default:
		return nil, pkgsftp.ErrSSHFxOpUnsupported
	}
}

type listerAt []os.FileInfo

func (l listerAt) ListAt(ls []os.FileInfo, offset int64) (int, error) {
	if offset >= int64(len(l)) {
		return 0, io.EOF
	}
	n := copy(ls, l[offset:])
	if n < len(ls) {
		return n, io.EOF
	}
	return n, nil
}
