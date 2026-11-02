package storage

import (
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	sdk "github.com/andre-carbajal/NaviServer/plugin-sdk"
	"naviserver/internal/domain"
)

func TestRecipeRevisionPinPersistsWithoutChangingLegacyServerFields(t *testing.T) {
	store, err := NewGormStore(filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	server := &domain.Server{ID: "recipe-server", Name: "Recipe World", FolderName: "recipe-world", PluginID: "game-recipes", TypeID: "recipe.example.dedicated", RecipeID: "example.dedicated", RecipeVersion: "1.0.0", RecipeDigest: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", ConfigurationRevision: 3, Configuration: json.RawMessage(`{"port":25565}`), Consent: json.RawMessage(`[{"id":"terms","version":"1"}]`), Endpoints: []sdk.Endpoint{{Name: "game", Protocol: "tcp", Port: 25565}}, Version: "1.0", Loader: "legacy-value", Port: 25565, RAM: 2048, Status: "STOPPED", CreatedAt: time.Now()}
	if err := store.SaveServer(server); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.GetServerByID(server.ID)
	if err != nil || loaded == nil {
		t.Fatalf("load server: %#v, %v", loaded, err)
	}
	if loaded.RecipeID != server.RecipeID || loaded.RecipeVersion != server.RecipeVersion || loaded.RecipeDigest != server.RecipeDigest {
		t.Fatalf("recipe pin not persisted: %#v", loaded)
	}
	if loaded.ConfigurationRevision != 3 || string(loaded.Configuration) != `{"port":25565}` || len(loaded.Endpoints) != 1 || loaded.Endpoints[0].Port != 25565 || string(loaded.Consent) != string(server.Consent) {
		t.Fatalf("recipe config, endpoint, revision or consent mapping changed: %#v", loaded)
	}
	if loaded.ID != server.ID || loaded.FolderName != server.FolderName || loaded.Loader != server.Loader || loaded.Port != server.Port || loaded.RAM != server.RAM {
		t.Fatalf("legacy fields changed: %#v", loaded)
	}
}
