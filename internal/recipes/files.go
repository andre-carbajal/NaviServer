package recipes

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

func WriteFiles(root string, files []FileOutput, configuration map[string]any) error {
	for _, output := range files {
		if !safeRelativePath(output.Path) {
			return errors.New("invalid recipe output path")
		}
		invalidVariable := false
		content := variableRef.ReplaceAllStringFunc(output.Content, func(reference string) string {
			match := variableRef.FindStringSubmatch(reference)
			value, ok := configuration[match[1]]
			if !ok {
				invalidVariable = true
				return ""
			}
			encoded, err := json.Marshal(value)
			if err != nil || len(encoded) == 0 || (encoded[0] != 't' && encoded[0] != 'f' && encoded[0] != '-' && (encoded[0] < '0' || encoded[0] > '9')) {
				invalidVariable = true
				return ""
			}
			return string(encoded)
		})
		if invalidVariable {
			return errors.New("recipe output references an unavailable or non-numeric variable")
		}
		target := filepath.Join(root, filepath.FromSlash(output.Path))
		relative, err := filepath.Rel(root, target)
		if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) || filepath.IsAbs(relative) {
			return errors.New("recipe output path escapes its staging directory")
		}
		if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
			return errors.New("cannot create recipe output directory")
		}
		file, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return errors.New("recipe output conflicts with an artifact file or could not be written")
		}
		_, writeErr := file.Write([]byte(content))
		closeErr := file.Close()
		if writeErr != nil || closeErr != nil {
			return errors.New("cannot finish writing recipe output")
		}
	}
	return nil
}
