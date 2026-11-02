package recipes

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

type zipFixtureEntry struct {
	name string
	data string
	mode os.FileMode
}

func makeZip(t *testing.T, entries ...zipFixtureEntry) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for _, entry := range entries {
		header := &zip.FileHeader{Name: entry.name, Method: zip.Deflate}
		if entry.mode != 0 {
			header.SetMode(entry.mode)
		}
		file, err := writer.CreateHeader(header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write([]byte(entry.data)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func TestExtractZipBoundsPathsAndSymlinks(t *testing.T) {
	root := t.TempDir()
	destination := filepath.Join(root, "stage")
	data := makeZip(t, zipFixtureEntry{name: "bin/server", data: "executable", mode: 0755})
	if err := ExtractArchive(data, "zip", destination); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(filepath.Join(destination, "bin", "server"))
	if err != nil || string(content) != "executable" {
		t.Fatalf("extracted file missing: %q, %v", content, err)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(filepath.Join(destination, "bin", "server"))
		if err != nil || info.Mode().Perm()&0111 == 0 {
			t.Fatal("executable bit was not preserved")
		}
	}

	for name, archive := range map[string][]byte{
		"traversal": makeZip(t, zipFixtureEntry{name: "../escape", data: "bad"}),
		"symlink":   makeZip(t, zipFixtureEntry{name: "link", data: "target", mode: os.ModeSymlink | 0777}),
	} {
		t.Run(name, func(t *testing.T) {
			target := filepath.Join(t.TempDir(), "stage")
			if err := ExtractArchive(archive, "zip", target); err == nil {
				t.Fatal("unsafe archive accepted")
			}
			if _, err := os.Lstat(target); !os.IsNotExist(err) {
				t.Fatalf("failed operation-owned stage was not cleaned: %v", err)
			}
		})
	}
}

func TestExtractArchiveEnforcesEntryAndExpansionLimits(t *testing.T) {
	root := t.TempDir()
	data := makeZip(t, zipFixtureEntry{name: "a", data: "1234"}, zipFixtureEntry{name: "b", data: "5678"})
	for name, limits := range map[string]archiveLimits{"entries": {entries: 1, expanded: 100}, "expanded": {entries: 10, expanded: 5}} {
		t.Run(name, func(t *testing.T) {
			stage := filepath.Join(t.TempDir(), "stage")
			if err := extractArchive(data, "zip", stage, limits); err == nil {
				t.Fatal("archive limit bypassed")
			}
			if _, err := os.Lstat(stage); !os.IsNotExist(err) {
				t.Fatalf("failed operation-owned stage was not cleaned: %v", err)
			}
		})
	}
	if err := ExtractArchive(data, "zip", filepath.Join(root, "stage")); err != nil {
		t.Fatalf("reasonable archive rejected: %v", err)
	}
}

func TestExtractTarGzipRejectsSpecialEntries(t *testing.T) {
	var buffer bytes.Buffer
	gz := gzip.NewWriter(&buffer)
	tarWriter := tar.NewWriter(gz)
	if err := tarWriter.WriteHeader(&tar.Header{Name: "link", Typeflag: tar.TypeSymlink, Linkname: "target", Mode: 0777}); err != nil {
		t.Fatal(err)
	}
	if err := tarWriter.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	stage := filepath.Join(t.TempDir(), "stage")
	if err := ExtractArchive(buffer.Bytes(), "tar.gz", stage); err == nil {
		t.Fatal("tar symlink accepted")
	}
	if _, err := os.Lstat(stage); !os.IsNotExist(err) {
		t.Fatalf("failed extraction stage was not cleaned: %v", err)
	}
}
