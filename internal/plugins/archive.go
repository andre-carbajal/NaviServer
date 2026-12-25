package plugins

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"naviserver/internal/updater"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"

	sdk "github.com/andre-carbajal/NaviServer/plugin-sdk"
)

func atomicFile(path string, b []byte) error {
	f, e := os.CreateTemp(filepath.Dir(path), ".transaction-")
	if e != nil {
		return e
	}
	n := f.Name()
	defer os.Remove(n)
	if e = f.Chmod(0600); e == nil {
		_, e = f.Write(b)
	}
	if e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e == nil {
		e = ce
	}
	if e != nil {
		return e
	}
	return os.Rename(n, path)
}

func extractPackage(b []byte, dir string) (sdk.Manifest, error) {
	var m sdk.Manifest
	z, e := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if e != nil {
		return m, e
	}
	if len(z.File) > 10000 {
		return m, errors.New("too many archive entries")
	}
	const maxExpandedPackageSize uint64 = 512 << 20
	var declaredTotal, extractedTotal uint64
	seen := map[string]bool{}
	for _, f := range z.File {
		name := f.Name
		trimmed := strings.TrimSuffix(name, "/")
		if trimmed == "" || trimmed == "." || strings.Contains(name, "\\") || path.IsAbs(name) || strings.Contains(name, ":") || path.Clean(name) != trimmed || strings.HasPrefix(name, "../") || name == ".." || seen[trimmed] {
			return m, errors.New("unsafe or duplicate archive path")
		}
		seen[trimmed] = true
		if f.Mode()&os.ModeSymlink != 0 || (!f.FileInfo().IsDir() && !f.Mode().IsRegular()) {
			return m, errors.New("archive special file forbidden")
		}
		if f.UncompressedSize64 > maxExpandedPackageSize-declaredTotal {
			return m, errors.New("expanded package exceeds limit")
		}
		declaredTotal += f.UncompressedSize64
		target := filepath.Join(dir, filepath.FromSlash(name))
		if f.FileInfo().IsDir() {
			if e = os.MkdirAll(target, 0700); e != nil {
				return m, e
			}
			continue
		}
		if e = os.MkdirAll(filepath.Dir(target), 0700); e != nil {
			return m, e
		}
		src, e := f.Open()
		if e != nil {
			return m, e
		}
		dst, e := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
		if e != nil {
			src.Close()
			return m, e
		}
		remaining := int64(maxExpandedPackageSize - extractedTotal)
		var written int64
		written, e = io.Copy(dst, io.LimitReader(src, remaining+1))
		extractedTotal += uint64(written)
		if extractedTotal > maxExpandedPackageSize {
			e = errors.New("expanded package exceeds limit")
		}
		src.Close()
		ce := dst.Close()
		if e == nil {
			e = ce
		}
		if e != nil {
			return m, e
		}
	}
	raw, e := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if e != nil {
		return m, errors.New("root manifest.json required")
	}
	if e = json.Unmarshal(raw, &m); e != nil {
		return m, e
	}
	if !identifier.MatchString(m.ID) || !sdk.VersionMatches(m.Version, "*") || m.SchemaVersion != sdk.SchemaVersion || m.ProtocolMajor != sdk.ProtocolMajor {
		return m, errors.New("invalid manifest identity/version/contract")
	}
	if e = sdk.ValidateManifest(m); e != nil {
		return m, e
	}
	if updater.CurrentVersion != "dev" && !sdk.VersionMatches(strings.TrimPrefix(updater.CurrentVersion, "v"), m.NaviServerRange) {
		return m, errors.New("incompatible NaviServer version")
	}
	if e = ValidateHostPlatform(m); e != nil {
		return m, e
	}
	supported := false
	for _, p := range m.Platforms {
		if p.OS == runtime.GOOS && p.Arch == runtime.GOARCH {
			supported = true
		}
	}
	if !supported {
		return m, errors.New("unsupported plugin platform")
	}
	paths := []string{m.EntryPoint}
	for _, u := range m.UI {
		paths = append(paths, u.Path)
		paths = append(paths, u.Resources...)
	}
	for _, p := range paths {
		if p == "" || p == "." || path.IsAbs(p) || strings.ContainsAny(p, "\\:") || path.Clean(p) != p || p == ".." || strings.HasPrefix(p, "../") {
			return m, errors.New("invalid manifest resource path")
		}
		info, e := os.Stat(filepath.Join(dir, filepath.FromSlash(p)))
		if e != nil || !info.Mode().IsRegular() {
			return m, errors.New("missing manifest resource")
		}
	}
	if e = validateManifestIcons(m, dir); e != nil {
		return m, e
	}
	return m, nil
}
