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

func TestPaperMetadataSkipsAlphaOnlyLeadingVersionsUnlessUnstableEnabled(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/projects/paper":
			_, _ = w.Write([]byte(`{"versions":{"26":["26.4","26.3"]}}`))
		case "/projects/paper/versions/26.4/builds":
			_, _ = w.Write([]byte(`[{"id":18,"channel":"ALPHA"}]`))
		case "/projects/paper/versions/26.3/builds":
			_, _ = w.Write([]byte(`[{"id":224,"channel":"STABLE"},{"id":225,"channel":"BETA"}]`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	previous := paperAPIURL
	paperAPIURL = server.URL + "/projects/paper"
	t.Cleanup(func() { paperAPIURL = previous })

	p := &PaperLoader{Context: context.Background()}

	stableMeta, err := p.GetMetadata(LoaderOptions{})
	if err != nil {
		t.Fatalf("stable GetMetadata failed: %v", err)
	}
	if stableMeta.LatestVersion != "26.3" {
		t.Fatalf("expected LatestVersion 26.3, got %q", stableMeta.LatestVersion)
	}
	if len(stableMeta.MinecraftVersions) != 1 || stableMeta.MinecraftVersions[0] != "26.3" {
		t.Fatalf("expected stable MinecraftVersions [26.3], got %#v", stableMeta.MinecraftVersions)
	}
	if len(stableMeta.BuildVersions) != 1 || stableMeta.BuildVersions[0] != "224" {
		t.Fatalf("expected stable BuildVersions [224], got %#v", stableMeta.BuildVersions)
	}

	unstableMeta, err := p.GetMetadata(LoaderOptions{IncludeUnstable: true})
	if err != nil {
		t.Fatalf("unstable GetMetadata failed: %v", err)
	}
	if unstableMeta.LatestVersion != "26.4" {
		t.Fatalf("expected unstable LatestVersion 26.4, got %q", unstableMeta.LatestVersion)
	}
	if len(unstableMeta.MinecraftVersions) != 2 || unstableMeta.MinecraftVersions[0] != "26.4" {
		t.Fatalf("expected unstable MinecraftVersions [26.4, 26.3], got %#v", unstableMeta.MinecraftVersions)
	}
	if len(unstableMeta.BuildVersions) != 1 || unstableMeta.BuildVersions[0] != "18" {
		t.Fatalf("expected unstable BuildVersions [18], got %#v", unstableMeta.BuildVersions)
	}
}
