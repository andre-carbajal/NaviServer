package domain

import (
	_ "embed"
	"encoding/json"
	"testing"
)

//go:embed testdata/legacy-server-v1.json
var legacyServerV1 []byte

func TestLegacyServerFixtureStillDecodesAndRoundTrips(t *testing.T) {
	var server Server
	if err := json.Unmarshal(legacyServerV1, &server); err != nil {
		t.Fatal(err)
	}
	if server.ID != "legacy-server-1" || server.FolderName != "legacy-java-world" || server.Port != 25565 {
		t.Fatalf("core server fields were not preserved: %#v", server)
	}
	encoded, err := json.Marshal(server)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"id", "name", "folderName", "version", "port", "status", "created_at"} {
		if _, ok := decoded[key]; !ok {
			t.Errorf("core API field %q disappeared after round trip", key)
		}
	}
	for _, retired := range []string{"loader", "ram", "customArgs", "javaVersion"} {
		if _, ok := decoded[retired]; ok {
			t.Errorf("retired legacy field %q should not be serialized at top level", retired)
		}
	}
}
