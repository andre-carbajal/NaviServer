package server

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	sdk "github.com/andre-carbajal/NaviServer/plugin-sdk"
	"github.com/google/uuid"
	"naviserver/internal/domain"
	"naviserver/internal/plugins"
	"naviserver/internal/recipes"
	"naviserver/internal/storage"
)

type recipeResolver map[string][]string

func (r recipeResolver) LookupIPAddr(_ context.Context, host string) ([]net.IPAddr, error) {
	addresses := make([]net.IPAddr, 0, len(r[host]))
	for _, address := range r[host] {
		addresses = append(addresses, net.IPAddr{IP: net.ParseIP(address)})
	}
	return addresses, nil
}

type recipeRoundTripper func(*http.Request) (*http.Response, error)

func (f recipeRoundTripper) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

func recipeArchive(t *testing.T, entries map[string]string) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for name, value := range entries {
		file, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write([]byte(value)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func recipeProvisionFixture(t *testing.T, archive []byte) (*Manager, *storage.GormStore, recipes.Revision) {
	t.Helper()
	root := t.TempDir()
	store, err := storage.NewGormStore(filepath.Join(root, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	pluginManager, err := plugins.NewManager(filepath.Join(root, "plugins"))
	if err != nil {
		t.Fatal(err)
	}
	recipeStore, err := recipes.NewStore(filepath.Join(root, "recipes"))
	if err != nil {
		t.Fatal(err)
	}
	pluginManager.SetRecipeStore(recipeStore)
	data, err := os.ReadFile(filepath.Join("..", "recipes", "testdata", "minimal-v1.json"))
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(archive)
	data = bytes.Replace(data, []byte("https://downloads.example.invalid/dedicated-1.0.0.zip"), []byte("https://downloads.example.test/server.zip"), 1)
	data = bytes.Replace(data, []byte("0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"), []byte(hex.EncodeToString(digest[:])), 1)
	var document recipes.Document
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatal(err)
	}
	document.Platforms = []sdk.Platform{{OS: runtime.GOOS, Arch: runtime.GOARCH}}
	data, err = json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	revision, err := pluginManager.ImportRecipe(data)
	if err != nil {
		t.Fatal(err)
	}
	manager := NewManager(filepath.Join(root, "servers"), store, nil)
	manager.Plugins = pluginManager
	manager.RecipeFetcher = recipes.Fetcher{
		Resolver: recipeResolver{"downloads.example.test": {"93.184.216.34"}},
		Transport: recipeRoundTripper(func(request *http.Request) (*http.Response, error) {
			if request.URL.Host != "downloads.example.test" {
				return nil, http.ErrUseLastResponse
			}
			return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(archive)), ContentLength: int64(len(archive))}, nil
		}),
	}
	return manager, store, revision
}

func TestRecipeProvisionStagesVerifiedFilesAndPersistsImmutablePin(t *testing.T) {
	archive := recipeArchive(t, map[string]string{"bin/server": "dedicated binary"})
	manager, store, revision := recipeProvisionFixture(t, archive)
	request := ProvisionRequest{
		ActorID: "admin", Name: "Recipe Server", PluginID: recipes.ProviderID, TypeID: revision.Document.TypeID(),
		Recipe:        func() *recipes.Ref { ref := revision.Ref(); return &ref }(),
		Configuration: map[string]any{"gamePort": 25565},
		Consent:       []sdk.ConsentReceipt{{ID: "example-terms", Version: "1", UserID: "admin", AcceptedAt: "2026-10-12T12:00:00Z"}},
	}
	record, err := manager.Provision(context.Background(), request)
	if err != nil {
		t.Fatal(err)
	}
	if record.Status != "STOPPED" || record.PluginID != recipes.ProviderID || record.RecipeID != revision.Document.ID || record.RecipeVersion != revision.Document.Version || record.RecipeDigest != revision.Digest || record.Port < 25565 || record.Port > 25600 || len(record.Endpoints) != 1 || record.Endpoints[0].Port != record.Port {
		t.Fatalf("recipe identity/configuration was not pinned: %#v", record)
	}
	stored, err := store.GetServerByID(record.ID)
	if err != nil || stored == nil || stored.RecipeDigest != revision.Digest {
		t.Fatalf("recipe pin was not persisted: %#v, %v", stored, err)
	}
	files, err := os.ReadDir(filepath.Join(manager.ServersPath, record.FolderName))
	if err != nil || len(files) != 2 {
		t.Fatalf("expected extracted binary and rendered config, got %v, %v", files, err)
	}
	config, err := os.ReadFile(filepath.Join(manager.ServersPath, record.FolderName, "config", "server.json"))
	if err != nil || string(config) != "{\"port\":"+strconv.Itoa(record.Port)+"}\n" {
		t.Fatalf("rendered configuration = %q, %v", config, err)
	}
	staging, err := filepath.Glob(filepath.Join(manager.ServersPath, ".recipe-stage-*"))
	if err != nil || len(staging) != 0 {
		t.Fatalf("operation staging was not cleaned: %v, %v", staging, err)
	}
}

func TestRecipeProvisionRequiresMatchingConsentBeforeFetching(t *testing.T) {
	archive := recipeArchive(t, map[string]string{"bin/server": "dedicated binary"})
	manager, _, revision := recipeProvisionFixture(t, archive)
	fetched := false
	manager.RecipeFetcher.Transport = recipeRoundTripper(func(*http.Request) (*http.Response, error) {
		fetched = true
		return nil, http.ErrUseLastResponse
	})
	ref := revision.Ref()
	_, err := manager.Provision(context.Background(), ProvisionRequest{ActorID: "admin", Name: "No Consent", PluginID: recipes.ProviderID, TypeID: revision.Document.TypeID(), Recipe: &ref})
	if err == nil || !strings.Contains(err.Error(), "terms") || fetched {
		t.Fatalf("missing consent reached the downloader: err=%v fetched=%v", err, fetched)
	}
}

func TestRecipeProvisionCancellationRemovesOnlyItsStagingDirectory(t *testing.T) {
	archive := recipeArchive(t, map[string]string{"bin/server": "dedicated binary"})
	manager, store, revision := recipeProvisionFixture(t, archive)
	ctx, cancel := context.WithCancel(context.Background())
	manager.RecipeFetcher.Transport = recipeRoundTripper(func(*http.Request) (*http.Response, error) {
		cancel()
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(archive)), ContentLength: int64(len(archive))}, nil
	})
	ref := revision.Ref()
	_, err := manager.Provision(ctx, ProvisionRequest{
		ActorID: "admin", Name: "Cancelled", PluginID: recipes.ProviderID, TypeID: revision.Document.TypeID(), Recipe: &ref,
		Consent: []sdk.ConsentReceipt{{ID: "example-terms", Version: "1", UserID: "admin", AcceptedAt: "2026-10-12T12:00:00Z"}},
	})
	if err == nil || !strings.Contains(err.Error(), "canceled") {
		t.Fatalf("cancelled provision returned %v", err)
	}
	servers, err := store.ListServers()
	if err != nil || len(servers) != 0 {
		t.Fatalf("cancelled recipe committed a server: %#v, %v", servers, err)
	}
	staging, err := filepath.Glob(filepath.Join(manager.ServersPath, ".recipe-stage-*"))
	if err != nil || len(staging) != 0 {
		t.Fatalf("cancelled operation left staging behind: %v, %v", staging, err)
	}
}

func TestRecipeProvisionRecoveryRemovesOnlyUncommittedOwnedPaths(t *testing.T) {
	manager, store, revision := recipeProvisionFixture(t, recipeArchive(t, map[string]string{"bin/server": "fixture"}))
	if err := os.MkdirAll(manager.ServersPath, 0700); err != nil {
		t.Fatal(err)
	}
	existingWorld := filepath.Join(manager.ServersPath, "imported-world")
	if err := os.MkdirAll(existingWorld, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(existingWorld, "level.dat"), []byte("keep imported data"), 0600); err != nil {
		t.Fatal(err)
	}
	operationID, serverID := uuid.NewString(), uuid.NewString()
	stageName := ".recipe-stage-" + operationID + "-fixture"
	stage := filepath.Join(manager.ServersPath, stageName)
	if err := os.Mkdir(stage, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stage, "partial.zip"), []byte("partial"), 0600); err != nil {
		t.Fatal(err)
	}
	folder := "partial-" + serverID[:8]
	finalDirectory := filepath.Join(manager.ServersPath, folder)
	if err := os.Mkdir(finalDirectory, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(finalDirectory, "world.dat"), []byte("owned incomplete output"), 0600); err != nil {
		t.Fatal(err)
	}
	journalPath, err := writeRecipeProvisionJournal(manager.ServersPath, recipeProvisionJournal{OperationID: operationID, ServerID: serverID, StageName: stageName, FolderName: folder, Recipe: revision.Ref()})
	if err != nil {
		t.Fatal(err)
	}
	if err := manager.RecoverRecipeProvisioning(); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{stage, finalDirectory, journalPath} {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Fatalf("uncommitted operation-owned path remains: %s (%v)", path, err)
		}
	}
	if data, err := os.ReadFile(filepath.Join(existingWorld, "level.dat")); err != nil || string(data) != "keep imported data" {
		t.Fatalf("recovery touched an imported world: %q %v", data, err)
	}
	if servers, err := store.ListServers(); err != nil || len(servers) != 0 {
		t.Fatalf("recovery unexpectedly committed a server: %#v %v", servers, err)
	}
	if _, err := manager.Plugins.ResolveRecipe(revision.Ref()); err != nil {
		t.Fatalf("recovery changed the imported recipe revision: %v", err)
	}
}

func TestRecipeProvisionRecoveryKeepsMatchingCommittedServerAndRejectsMismatch(t *testing.T) {
	for _, mismatch := range []bool{false, true} {
		t.Run(map[bool]string{false: "keep-commit", true: "reject-mismatch"}[mismatch], func(t *testing.T) {
			manager, store, revision := recipeProvisionFixture(t, recipeArchive(t, map[string]string{"bin/server": "fixture"}))
			serverID, operationID := uuid.NewString(), uuid.NewString()
			folder := "committed-" + serverID[:8]
			stageName := ".recipe-stage-" + operationID + "-fixture"
			stage := filepath.Join(manager.ServersPath, stageName)
			finalDirectory := filepath.Join(manager.ServersPath, folder)
			if err := os.MkdirAll(stage, 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(finalDirectory, 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(finalDirectory, "world.dat"), []byte("committed"), 0600); err != nil {
				t.Fatal(err)
			}
			serverDigest := revision.Digest
			if mismatch {
				serverDigest = "different-digest"
			}
			if err := store.SaveServer(&domain.Server{ID: serverID, Name: "Committed", FolderName: folder, PluginID: recipes.ProviderID, TypeID: revision.Document.TypeID(), RecipeID: revision.Document.ID, RecipeVersion: revision.Document.Version, RecipeDigest: serverDigest, Status: "STOPPED"}); err != nil {
				t.Fatal(err)
			}
			journalPath, err := writeRecipeProvisionJournal(manager.ServersPath, recipeProvisionJournal{OperationID: operationID, ServerID: serverID, StageName: stageName, FolderName: folder, Recipe: revision.Ref()})
			if err != nil {
				t.Fatal(err)
			}
			err = manager.RecoverRecipeProvisioning()
			if mismatch {
				if err == nil {
					t.Fatal("journal mismatch was not rejected")
				}
				if _, err := os.Stat(filepath.Join(finalDirectory, "world.dat")); err != nil {
					t.Fatalf("mismatch recovery deleted committed data: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(filepath.Join(finalDirectory, "world.dat")); err != nil {
				t.Fatalf("matching committed data was removed: %v", err)
			}
			for _, path := range []string{stage, journalPath} {
				if _, err := os.Lstat(path); !os.IsNotExist(err) {
					t.Fatalf("completed journal path remains: %s (%v)", path, err)
				}
			}
		})
	}
}
