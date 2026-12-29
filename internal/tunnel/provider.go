package tunnel

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"naviserver/internal/domain"
)

// Provider defines a tunnel backend (playit.gg).
type Provider interface {
	Name() string
	DefaultBinary() string
	BuildCommand(t domain.Tunnel, secret string) (bin string, args []string, env []string, err error)
	ParsePublicAddress(line string, t domain.Tunnel) string
}

var rePlayitAddr = regexp.MustCompile(`\b[a-zA-Z0-9-]+(?:\.[a-zA-Z0-9-]+)*\.(?:gl\.)?(?:joinmc\.link|(?:at\.|tun\.)?ply\.gg|playit\.gg)(?::\d+)?\b`)

// --- Playit.gg Provider ---

type PlayitProvider struct{}

func (PlayitProvider) Name() string          { return domain.TunnelProviderPlayit }
func (PlayitProvider) DefaultBinary() string { return "playit" }

func (PlayitProvider) BuildCommand(t domain.Tunnel, secret string) (string, []string, []string, error) {
	bin := strings.TrimSpace(t.BinaryPath)
	if bin == "" {
		bin = "playit"
	}

	var args []string
	var env []string
	if strings.TrimSpace(secret) != "" {
		env = append(env, "PLAYIT_SECRET_KEY="+strings.TrimSpace(secret))
		args = append(args, "--secret", strings.TrimSpace(secret))
	}
	hasSocketFlag := false
	for _, a := range t.Args {
		if a == "--socket-path" || strings.HasPrefix(a, "--socket-path=") {
			hasSocketFlag = true
			break
		}
	}
	if !hasSocketFlag && strings.TrimSpace(t.ID) != "" {
		shortID := strings.TrimSpace(t.ID)
		if len(shortID) > 12 {
			shortID = shortID[:12]
		}
		if runtime.GOOS == "windows" {
			args = append(args, "--socket-path", `\\.\pipe\naviserver-playit-`+shortID)
		} else {
			args = append(args, "--socket-path", filepath.Join(os.TempDir(), "nvs-playit-"+shortID+".sock"))
		}
	}
	if len(t.Args) > 0 {
		args = append(args, t.Args...)
	}
	return bin, args, env, nil
}

func (PlayitProvider) ParsePublicAddress(line string, t domain.Tunnel) string {
	if match := rePlayitAddr.FindString(line); match != "" {
		return match
	}
	lower := strings.ToLower(line)
	if t.Hostname != "" && (strings.Contains(lower, "tunnel running") || strings.Contains(lower, "tunnel registered") || strings.Contains(lower, "ready")) {
		return t.Hostname
	}
	return ""
}
