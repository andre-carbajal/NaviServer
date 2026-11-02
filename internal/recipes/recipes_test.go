package recipes

import (
	"bytes"
	_ "embed"
	sdk "github.com/andre-carbajal/NaviServer/plugin-sdk"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

//go:embed testdata/minimal-v1.json
var minimalV1 []byte

//go:embed testdata/provider-v2.json
var providerV2 []byte

func TestParseV1FixtureAndCanonicalDigest(t *testing.T) {
	revision, err := Parse(minimalV1)
	if err != nil {
		t.Fatal(err)
	}
	if revision.Document.TypeID() != "recipe.example.dedicated" || revision.Ref().Digest != revision.Digest {
		t.Fatalf("unexpected recipe identity: %#v", revision.Ref())
	}
	compact := bytes.ReplaceAll(minimalV1, []byte("\n"), []byte(" "))
	same, err := Parse(compact)
	if err != nil {
		t.Fatal(err)
	}
	if revision.Digest != same.Digest {
		t.Fatalf("formatting changed canonical digest: %s != %s", revision.Digest, same.Digest)
	}
}

func TestRecipeV2RequiresReciprocalProviderForOptionalCapabilities(t *testing.T) {
	revision, err := Parse(providerV2)
	if err != nil {
		t.Fatal(err)
	}
	if revision.Document.SchemaVersion != ProviderSchemaVersion || revision.Document.Provider == nil || revision.Document.Provider.PluginID != "recipe-tools" {
		t.Fatalf("provider binding not parsed: %#v", revision.Document)
	}
	withoutProvider := revision.Document
	withoutProvider.Provider = nil
	if err := Validate(withoutProvider); err == nil {
		t.Fatal("provider-specific capability without provider binding accepted")
	}
	legacy := revision.Document
	legacy.SchemaVersion = SchemaVersion
	if err := Validate(legacy); err == nil {
		t.Fatal("recipe v1 accepted the v2 binding/capabilities")
	}
	invalidRange := revision.Document
	invalidRange.Provider.VersionRange = "not-a-range"
	if err := Validate(invalidRange); err == nil {
		t.Fatal("invalid provider compatibility range accepted")
	}
}

func TestRecipeHostCompatibilityUsesDeclaredOSArchitectureAndDistribution(t *testing.T) {
	revision, err := Parse(minimalV1)
	if err != nil {
		t.Fatal(err)
	}
	if !revision.Document.SupportsHost("linux", "amd64", "") {
		t.Fatal("declared Linux x86_64 platform was rejected")
	}
	for _, host := range [][3]string{{"linux", "arm64", ""}, {"windows", "amd64", ""}} {
		if revision.Document.SupportsHost(host[0], host[1], host[2]) {
			t.Fatalf("unsupported host accepted: %#v", host)
		}
	}
	ubuntuOnly := revision.Document
	ubuntuOnly.Platforms[0].Distribution = "ubuntu"
	if !ubuntuOnly.SupportsHost("linux", "amd64", "ubuntu") || ubuntuOnly.SupportsHost("linux", "amd64", "fedora") {
		t.Fatal("distribution-specific platform compatibility was not enforced")
	}
}

func TestHostPlatformReadsLinuxDistributionID(t *testing.T) {
	if got := distributionID([]byte("NAME=Ubuntu\nID=\"ubuntu\"\nID_LIKE=debian\n")); got != "ubuntu" {
		t.Fatalf("distribution ID = %q", got)
	}
	if got := distributionID([]byte("NAME=Unknown\n")); got != "" {
		t.Fatalf("missing distribution ID = %q", got)
	}
}

func TestSafeRelativePathRejectsPortableFilesystemAliases(t *testing.T) {
	for _, value := range []string{"CON", "nul.txt", "dir/COM1.log", "file.", "file ", "a:b", "bad?name", "line\nbreak", "../escape", "dir\\escape"} {
		if safeRelativePath(value) {
			t.Errorf("accepted unsafe path %q", value)
		}
	}
	for _, value := range []string{"bin/server", "config/server.json", "mods/game.jar"} {
		if !safeRelativePath(value) {
			t.Errorf("rejected safe relative path %q", value)
		}
	}
}

func TestRecipeConsentRequiresExactServerRecordedReceipts(t *testing.T) {
	terms := []sdk.ConsentRequirement{{ID: "terms", Title: "Terms", URL: "https://example.invalid/terms", Version: "v1"}}
	receipts := []sdk.ConsentReceipt{{ID: "terms", Version: "v1", UserID: "admin", AcceptedAt: "2026-10-12T12:00:00Z"}}
	if err := ValidateConsent(terms, receipts, "admin"); err != nil {
		t.Fatalf("valid receipt rejected: %v", err)
	}
	for name, test := range map[string]struct {
		receipts []sdk.ConsentReceipt
		actor    string
	}{
		"missing":           {nil, "admin"},
		"wrong version":     {[]sdk.ConsentReceipt{{ID: "terms", Version: "v2", UserID: "admin", AcceptedAt: receipts[0].AcceptedAt}}, "admin"},
		"wrong actor":       {[]sdk.ConsentReceipt{{ID: "terms", Version: "v1", UserID: "user", AcceptedAt: receipts[0].AcceptedAt}}, "admin"},
		"invalid timestamp": {[]sdk.ConsentReceipt{{ID: "terms", Version: "v1", UserID: "admin", AcceptedAt: "today"}}, "admin"},
	} {
		t.Run(name, func(t *testing.T) {
			if err := ValidateConsent(terms, test.receipts, test.actor); err == nil {
				t.Fatal("invalid terms receipt accepted")
			}
		})
	}
}

func TestParseRejectsMalformedOrUnsafeRecipe(t *testing.T) {
	cases := map[string][]byte{
		"duplicate key":                    bytes.Replace(minimalV1, []byte(`"schemaVersion": 1,`), []byte(`"schemaVersion": 1, "schemaVersion": 1,`), 1),
		"trailing value":                   append(append([]byte(nil), minimalV1...), []byte(` {}`)...),
		"unknown field":                    bytes.Replace(minimalV1, []byte(`"schemaVersion": 1,`), []byte(`"schemaVersion": 1, "unknown": true,`), 1),
		"private ip":                       bytes.Replace(minimalV1, []byte("downloads.example.invalid"), []byte("127.0.0.1"), 1),
		"credential URL":                   bytes.Replace(minimalV1, []byte("https://downloads.example.invalid"), []byte("https://user:pass@downloads.example.invalid"), 1),
		"signed query URL":                 bytes.Replace(minimalV1, []byte("dedicated-1.0.0.zip"), []byte("dedicated-1.0.0.zip?token=secret"), 1),
		"empty query delimiter":            bytes.Replace(minimalV1, []byte("dedicated-1.0.0.zip\""), []byte("dedicated-1.0.0.zip?\""), 1),
		"empty fragment delimiter":         bytes.Replace(minimalV1, []byte("dedicated-1.0.0.zip\""), []byte("dedicated-1.0.0.zip#\""), 1),
		"nonstandard port":                 bytes.Replace(minimalV1, []byte("downloads.example.invalid/"), []byte("downloads.example.invalid:8443/"), 1),
		"bad digest":                       bytes.Replace(minimalV1, []byte("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"), []byte("not-a-digest"), 1),
		"unsupported archive":              bytes.Replace(minimalV1, []byte(`"format": "zip"`), []byte(`"format": "rar"`), 1),
		"unsafe terms URL":                 bytes.Replace(minimalV1, []byte("https://terms.example.invalid"), []byte("http://terms.example.invalid"), 1),
		"invalid terms ID":                 bytes.Replace(minimalV1, []byte(`"id": "example-terms"`), []byte(`"id": "bad id"`), 1),
		"empty terms title":                bytes.Replace(minimalV1, []byte(`"title": "Example terms"`), []byte(`"title": " "`), 1),
		"path traversal":                   bytes.Replace(minimalV1, []byte(`"path": "config/server.json"`), []byte(`"path": "../server.json"`), 1),
		"absolute executable":              bytes.Replace(minimalV1, []byte(`"executable": "bin/server"`), []byte(`"executable": "/bin/server"`), 1),
		"argument NUL":                     bytes.Replace(minimalV1, []byte(`"args": ["--port", "{{var:gamePort}}"]`), []byte(`"args": ["--port", "\u0000"]`), 1),
		"unknown variable":                 bytes.Replace(minimalV1, []byte("{{var:gamePort}}"), []byte("{{var:missing}}"), 1),
		"unknown environment variable":     bytes.Replace(minimalV1, []byte(`"SERVER_MODE": "dedicated"`), []byte(`"SERVER_MODE": "{{var:missing}}"`), 1),
		"invalid endpoint variable bounds": bytes.Replace(minimalV1, []byte(`"minimum": 1`), []byte(`"minimum": 0`), 1),
		"unsupported minimum host version": bytes.Replace(minimalV1, []byte(`"arch": "amd64"`), []byte(`"arch": "amd64", "minVersion": "1.0"`), 1),
		"secret schema":                    bytes.Replace(minimalV1, []byte(`"type": "integer",`), []byte(`"type": "integer", "secret": true,`), 1),
		"reserved environment":             bytes.Replace(minimalV1, []byte(`"SERVER_MODE"`), []byte(`"PATH"`), 1),
		"external library path":            bytes.Replace(minimalV1, []byte(`"SERVER_MODE": "dedicated"`), []byte(`"LD_LIBRARY_PATH": "/tmp"`), 1),
		"invalid readiness":                bytes.Replace(minimalV1, []byte(`"stdoutPattern": "^Server ready$"`), []byte(`"stdoutPattern": "("`), 1),
		"stop injection":                   bytes.Replace(minimalV1, []byte(`"command": "stop"`), []byte(`"command": "stop\nmalicious"`), 1),
		"oversized":                        bytes.Repeat([]byte("x"), MaxDocument+1),
	}
	for name, input := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Parse(input); err == nil {
				t.Fatal("expected recipe rejection")
			}
		})
	}
}

func TestRecipeAllowsOnlyInstanceRelativeSharedLibraries(t *testing.T) {
	input := bytes.Replace(minimalV1, []byte(`"SERVER_MODE": "dedicated"`), []byte(`"LD_LIBRARY_PATH": "."`), 1)
	if _, err := Parse(input); err != nil {
		t.Fatalf("instance-relative library path should be accepted: %v", err)
	}
	input = bytes.Replace(input, []byte(`"LD_LIBRARY_PATH": "."`), []byte(`"LD_LIBRARY_PATH": "./lib"`), 1)
	if _, err := Parse(input); err == nil {
		t.Fatal("non-root library path inside the instance was accepted")
	}
}

func TestStoreKeepsRevisionsImmutableAndResolvable(t *testing.T) {
	store, err := NewStore(filepath.Join(t.TempDir(), "recipes"))
	if err != nil {
		t.Fatal(err)
	}
	first, err := store.Import(minimalV1)
	if err != nil {
		t.Fatal(err)
	}
	formatted := bytes.ReplaceAll(minimalV1, []byte("\n"), []byte(" "))
	again, err := store.Import(formatted)
	if err != nil || again.Digest != first.Digest {
		t.Fatalf("same canonical revision should be idempotent: %#v, %v", again, err)
	}
	changed := bytes.Replace(minimalV1, []byte("Example Dedicated Server"), []byte("Changed Dedicated Server"), 1)
	if _, err := store.Import(changed); err == nil || !strings.Contains(err.Error(), "immutable") {
		t.Fatalf("same identity/version with changed content must conflict, got %v", err)
	}
	resolved, err := store.Resolve(first.Ref())
	if err != nil || resolved.Digest != first.Digest {
		t.Fatalf("could not resolve pinned revision: %#v, %v", resolved, err)
	}
	if _, err := store.Resolve(Ref{ID: first.Document.ID, Version: first.Document.Version, Digest: strings.Repeat("0", 64)}); err == nil {
		t.Fatal("mismatched digest resolved")
	}
	listed, err := store.List()
	if err != nil || len(listed) != 1 || listed[0].Digest != first.Digest {
		t.Fatalf("unexpected registry contents: %#v, %v", listed, err)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(filepath.Join(store.root, first.Document.ID, first.Document.Version+".json"))
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0600 {
			t.Fatalf("recipe file permissions = %o, want 600", info.Mode().Perm())
		}
	}
}

func TestStoreRejectsSymlinkedRegistryEntries(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink fixture requires developer-mode/privilege support on Windows")
	}
	store, err := NewStore(filepath.Join(t.TempDir(), "recipes"))
	if err != nil {
		t.Fatal(err)
	}
	revision, err := store.Import(minimalV1)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(store.root, revision.Document.ID, revision.Document.Version+".json")
	outside := filepath.Join(t.TempDir(), "outside.json")
	if err := os.WriteFile(outside, minimalV1, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, file); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Resolve(revision.Ref()); err == nil {
		t.Fatal("resolved a symlinked recipe revision")
	}
	if _, err := store.List(); err == nil {
		t.Fatal("listed a symlinked recipe revision")
	}
}
