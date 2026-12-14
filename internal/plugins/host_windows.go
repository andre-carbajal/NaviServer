//go:build windows

package plugins

import (
	"io"
	"os"
	"os/exec"
	"syscall"
)

const createNoWindow = 0x08000000

func configurePluginCommand(cmd *exec.Cmd, diagnostics io.Writer) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: createNoWindow,
	}
	if file, ok := diagnostics.(*os.File); ok {
		if file == nil {
			return
		}
		fd := file.Fd()
		if fd == 0 || fd == uintptr(syscall.InvalidHandle) {
			return
		}
		if t, err := syscall.GetFileType(syscall.Handle(fd)); err != nil || t == syscall.FILE_TYPE_UNKNOWN {
			return
		}
	}
	cmd.Stderr = diagnostics
}
