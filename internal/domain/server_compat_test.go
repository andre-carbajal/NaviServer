package domain

import (
	_ "embed"
	"encoding/json"
	"strings"
	"testing"

	sdk "github.com/andre-carbajal/naviserver-plugin-sdk"
)

//go:embed testdata/legacy-server-v1.json
var legacyServerV1 []byte

func TestLegacyServerFixtureStillDecodesAndRoundTrips(t *testing.T) {
	var server Server
	if err := json.Unmarshal(legacyServerV1, &server); err != nil {
		t.Fatal(err)
	}
	if server.ID != "legacy-server-1" || server.FolderName != "legacy-java-world" || server.Loader != "paper" || server.Port != 25565 || server.RAM != 4096 {
		t.Fatalf("legacy server fields were not preserved: %#v", server)
	}
	encoded, err := json.Marshal(server)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"id", "name", "folderName", "version", "loader", "port", "ram", "status", "customArgs", "created_at"} {
		if _, ok := decoded[key]; !ok {
			t.Errorf("legacy API field %q disappeared after round trip", key)
		}
	}
}

func TestRecipeServerJSONAddsPinAndEndpointsWithoutPrivateConfiguration(t *testing.T) {
	server := Server{
		ID: "recipe-server", Name: "World", PluginID: "game-recipes", ProviderID: "recipe-tools", TypeID: "recipe.example",
		RecipeID: "example", RecipeVersion: "2.0.0", RecipeDigest: "sha256", ConfigurationRevision: 4,
		Configuration: json.RawMessage(`{"password":"private"}`), Consent: json.RawMessage(`[{"id":"terms"}]`),
		Endpoints: []sdk.Endpoint{{Name: "game", Protocol: "udp", Port: 19132}},
	}
	encoded, err := json.Marshal(server)
	if err != nil {
		t.Fatal(err)
	}
	var response map[string]any
	if err := json.Unmarshal(encoded, &response); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"pluginId", "providerId", "typeId", "recipeId", "recipeVersion", "recipeDigest", "configurationRevision", "endpoints"} {
		if _, ok := response[key]; !ok {
			t.Errorf("recipe DTO omitted %q: %s", key, encoded)
		}
	}
	if strings.Contains(string(encoded), "private") || strings.Contains(string(encoded), "consent") {
		t.Fatalf("server JSON leaked private config or consent: %s", encoded)
	}
}
