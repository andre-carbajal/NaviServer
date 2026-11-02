package loader

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStablePaperVersionsIncludesNewCalendarVersionsFirst(t *testing.T) {
	versions := stablePaperVersions(map[string][]string{
		"26.1": {"26.1.2", "26.1.1"},
		"1.21": {"1.21.11", "1.21.11-rc1", "1.21.10"},
	})

	expected := []string{"26.1.2", "26.1.1", "1.21.11", "1.21.10"}
	if len(versions) != len(expected) {
		t.Fatalf("expected %d versions, got %d: %#v", len(expected), len(versions), versions)
	}
	for i, want := range expected {
		if versions[i] != want {
			t.Fatalf("version %d mismatch: got %s want %s (all: %#v)", i, versions[i], want, versions)
		}
	}
}

func TestStablePaperBuildsExcludesExperimentalChannels(t *testing.T) {
	builds := []paperBuild{{ID: 226, Channel: "EXPERIMENTAL"}, {ID: 224, Channel: "STABLE"}, {ID: 225, Channel: "EXPERIMENTAL"}, {ID: 223, Channel: "STABLE"}}
	got := stablePaperBuilds(builds)
	if len(got) != 2 || got[0].ID != 224 || got[1].ID != 223 {
		t.Fatalf("stable Paper builds mismatch: %+v", got)
	}
}

func TestPaperDownloadVerifiesSHA256BeforeKeepingFile(t *testing.T) {
	data := []byte("temporary Paper server artifact")
	digest := sha256.Sum256(data)
	checksum := hex.EncodeToString(digest[:])
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("User-Agent"); got != loaderUserAgent {
			t.Errorf("User-Agent mismatch: got %q want %q", got, loaderUserAgent)
		}
		_, _ = w.Write(data)
	}))
	defer server.Close()

	loader := &PaperLoader{Context: context.Background()}
	path := filepath.Join(t.TempDir(), "server.jar")
	if err := loader.downloadFile(server.URL, path, checksum, nil); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != string(data) {
		t.Fatalf("verified download changed: got=%q err=%v", got, err)
	}

	badPath := filepath.Join(t.TempDir(), "server.jar")
	err := loader.downloadFile(server.URL, badPath, strings.Repeat("0", 64), nil)
	if err == nil || !strings.Contains(err.Error(), "SHA-256 mismatch") {
		t.Fatalf("checksum mismatch was accepted: %v", err)
	}
	if _, statErr := os.Stat(badPath); !os.IsNotExist(statErr) {
		t.Fatalf("unverified Paper artifact remained on disk: %v", statErr)
	}
}
