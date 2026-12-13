package iconassets

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestEmbeddedIconsExportAsPNGAssets(t *testing.T) {
	for _, item := range []struct {
		name  string
		write func(string) error
	}{{Java, WriteJava}, {Bedrock, WriteBedrock}} {
		dir := t.TempDir()
		if err := item.write(dir); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, "assets", item.name)
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if len(data) > 2*1024*1024 {
			t.Fatalf("%s exceeds 2 MiB: %d bytes", item.name, len(data))
		}
		config, err := png.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			t.Fatalf("%s is not a PNG: %v", item.name, err)
		}
		if config.Width > 1024 || config.Height > 1024 {
			t.Fatalf("%s exceeds 1024 px: %dx%d", item.name, config.Width, config.Height)
		}
	}

	dir := t.TempDir()
	if err := WriteJava(dir); err != nil {
		t.Fatal(err)
	}
	for _, rel := range JavaLoaderResourcePaths() {
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("missing loader icon %s: %v", rel, err)
		}
		if len(data) < 12 || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
			t.Fatalf("%s is not a valid WebP image", rel)
		}
	}
}
