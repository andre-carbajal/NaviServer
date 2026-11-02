//go:build windows

package plugins

import (
	"fmt"
	"golang.org/x/sys/windows"
)

func windowsVersion() string {
	version := windows.RtlGetVersion()
	return fmt.Sprintf("%d.%d.%d", version.MajorVersion, version.MinorVersion, version.BuildNumber)
}
