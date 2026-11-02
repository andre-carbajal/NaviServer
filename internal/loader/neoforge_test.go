package loader

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNeoForgeMetadataStableFiltering(t *testing.T) {
	fixture := []string{"26.3.0.9-beta", "26.3.0.8-alpha", "26.3.0.7-snapshot", "26.2.0.1-rc1", "21.1.101-beta", "21.1.100", "21.1.99"}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(NeoForgeVersionsResponse{Versions: fixture})
	}))
	defer s.Close()
	l := &NeoForgeLoader{APIURL: s.URL}
	stable, err := l.GetMetadata(LoaderOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(stable.MinecraftVersions) != 1 || stable.LatestVersion != "1.21.1" {
		t.Fatalf("unstable-only MC targets leaked: %+v", stable)
	}
	if len(stable.LoaderVersions) != 2 {
		t.Fatalf("stable loaders %+v", stable.LoaderVersions)
	}
	for _, v := range stable.LoaderVersions {
		if neoForgeUnstable(v) {
			t.Fatal("unstable loader leaked", v)
		}
	}
	unstable, err := l.GetMetadata(LoaderOptions{IncludeUnstable: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(unstable.MinecraftVersions) <= 1 || len(unstable.LoaderVersions) == 0 || !strings.Contains(unstable.LoaderVersions[0], "-") {
		t.Fatalf("unstable toggle ineffective: %+v", unstable)
	}
	explicit, err := l.GetMetadata(LoaderOptions{MCVersion: "26.3.0"})
	if err != nil {
		t.Fatal(err)
	}
	if len(explicit.LoaderVersions) != 0 {
		t.Fatalf("explicit beta target accepted as stable: %+v", explicit)
	}
}
