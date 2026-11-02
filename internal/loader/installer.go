package loader

import (
	"context"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
)

func installerCommand(javaPath, destDir string, contexts ...context.Context) (*exec.Cmd, error) {
	javaPath = strings.TrimSpace(javaPath)
	if javaPath == "" || !filepath.IsAbs(javaPath) {
		return nil, fmt.Errorf("an absolute Java path is required to run the installer")
	}

	ctx := context.Background()
	if len(contexts) > 0 && contexts[0] != nil {
		ctx = contexts[0]
	}
	cmd := exec.CommandContext(ctx, javaPath, "-jar", "installer.jar", "--installServer")
	cmd.Dir = destDir
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	return cmd, nil
}
