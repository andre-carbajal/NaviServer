package iconassets

import (
	"embed"
	"os"
	"path/filepath"
)

const (
	Java    = "minecraft-java.png"
	Bedrock = "minecraft-bedrock.png"
)

//go:embed *.png
var files embed.FS

func WriteJava(directory string) error    { return write(directory, Java) }
func WriteBedrock(directory string) error { return write(directory, Bedrock) }

func write(directory, name string) error {
	data, err := files.ReadFile(name)
	if err != nil {
		return err
	}
	assets := filepath.Join(directory, "assets")
	if err := os.MkdirAll(assets, 0755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(assets, name), data, 0644)
}
