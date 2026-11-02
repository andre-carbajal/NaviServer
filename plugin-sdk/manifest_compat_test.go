package pluginsdk

import (
	_ "embed"
	"encoding/json"
	"testing"
)

//go:embed testdata/protocol-v1-manifest.json
var protocolV1Manifest []byte

func TestProtocolV1ManifestCompatibilityFixture(t *testing.T) {
	var manifest Manifest
	if err := json.Unmarshal(protocolV1Manifest, &manifest); err != nil {
		t.Fatal(err)
	}
	if err := ValidateManifest(manifest); err != nil {
		t.Fatalf("previously valid protocol-v1 manifest stopped loading: %v", err)
	}
	if manifest.ProtocolMajor != ProtocolMajor || manifest.SchemaVersion != SchemaVersion {
		t.Fatalf("compatibility fixture changed major: protocol=%d schema=%d", manifest.ProtocolMajor, manifest.SchemaVersion)
	}
}
