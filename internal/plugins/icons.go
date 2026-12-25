package plugins

import (
	"fmt"
	sdk "github.com/andre-carbajal/naviserver-plugin-sdk"
	"image/png"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const maxPluginIconSize = 2 << 20

func validateManifestIcons(manifest sdk.Manifest, directory string) error {
	icons := []string{manifest.Icon}
	for _, serverType := range manifest.Types {
		icons = append(icons, serverType.Icon)
	}
	hasIcon := false
	for _, icon := range icons {
		if icon != "" {
			hasIcon = true
			break
		}
	}
	if !hasIcon {
		return nil
	}
	root, err := filepath.EvalSymlinks(directory)
	if err != nil {
		return fmt.Errorf("plugin icon directory unavailable")
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return fmt.Errorf("plugin icon directory unavailable")
	}
	for _, icon := range icons {
		if icon == "" {
			continue
		}
		if path.IsAbs(icon) || strings.ContainsAny(icon, "\\:") || path.Clean(icon) != icon || icon == ".." || strings.HasPrefix(icon, "../") || icon == manifest.EntryPoint || icon == "manifest.json" || !strings.HasSuffix(icon, ".png") {
			return fmt.Errorf("invalid plugin icon path")
		}
		for part := range strings.SplitSeq(icon, "/") {
			if strings.HasPrefix(part, ".") {
				return fmt.Errorf("invalid plugin icon path")
			}
		}
		path, err := filepath.EvalSymlinks(filepath.Join(root, filepath.FromSlash(icon)))
		if err != nil {
			return fmt.Errorf("plugin icon missing")
		}
		path, err = filepath.Abs(path)
		if err != nil || !strings.HasPrefix(path, root+string(os.PathSeparator)) {
			return fmt.Errorf("plugin icon path escapes package")
		}
		if err := validatePNGIcon(path); err != nil {
			return fmt.Errorf("invalid plugin PNG icon: %w", err)
		}
	}
	return nil
}

func validatePNGIcon(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	return ValidateIconFile(file)
}

// ValidateIconFile validates the same open file that the API will serve.
func ValidateIconFile(file *os.File) error {
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > maxPluginIconSize {
		return fmt.Errorf("invalid image size")
	}
	config, err := png.DecodeConfig(io.LimitReader(file, maxPluginIconSize+1))
	if err != nil || config.Width < 1 || config.Height < 1 || config.Width > 1024 || config.Height > 1024 {
		return fmt.Errorf("invalid PNG dimensions or data")
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if _, err := png.Decode(io.LimitReader(file, maxPluginIconSize+1)); err != nil {
		return fmt.Errorf("invalid PNG image: %w", err)
	}
	return nil
}
