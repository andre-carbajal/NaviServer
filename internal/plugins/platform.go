package plugins

import (
	"fmt"
	sdk "github.com/andre-carbajal/NaviServer/plugin-sdk"
	"os"
	"runtime"
	"strings"
)

func normalizeSystemVersion(version string) string {
	parts := strings.Split(version, ".")
	if len(parts) < 2 {
		parts = append(parts, "0")
	}
	if len(parts) < 3 {
		parts = append(parts, "0")
	}
	for i := range parts {
		if parts[i] == "" {
			return ""
		}
		for j := 0; j < len(parts[i]); j++ {
			if parts[i][j] < '0' || parts[i][j] > '9' {
				return ""
			}
		}
		parts[i] = strings.TrimLeft(parts[i], "0")
		if parts[i] == "" {
			parts[i] = "0"
		}
	}
	return strings.Join(parts, ".")
}
func ValidateHostPlatform(manifest sdk.Manifest) error {
	distribution, version := "", ""
	if runtime.GOOS == "linux" {
		raw, err := os.ReadFile("/etc/os-release")
		if err == nil {
			for line := range strings.SplitSeq(string(raw), "\n") {
				parts := strings.SplitN(line, "=", 2)
				if len(parts) != 2 {
					continue
				}
				value := strings.Trim(parts[1], "\"'")
				if parts[0] == "ID" {
					distribution = value
				}
				if parts[0] == "VERSION_ID" {
					version = value
				}
			}
		}
	}
	if runtime.GOOS == "windows" {
		version = windowsVersion()
	}
	for _, platform := range manifest.Platforms {
		if platform.OS != runtime.GOOS || platform.Arch != runtime.GOARCH {
			continue
		}
		if platform.Distribution != "" && platform.Distribution != distribution {
			continue
		}
		if platform.MinVersion != "" {
			required := normalizeSystemVersion(platform.MinVersion)
			actual := normalizeSystemVersion(version)
			if required == "" || actual == "" || !sdk.VersionMatches(actual, ">="+required) {
				continue
			}
		}
		return nil
	}
	return fmt.Errorf("plugin does not support this operating system, architecture or distribution version")
}
