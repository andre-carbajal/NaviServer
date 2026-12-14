//go:build !windows

package plugins

import (
	"io"
	"os/exec"
)

func configurePluginCommand(cmd *exec.Cmd, diagnostics io.Writer) {
	cmd.Stderr = diagnostics
}
