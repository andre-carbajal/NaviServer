package tunnel

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"naviserver/internal/domain"
)

// Provider defines a pluggable tunnel backend (cloudflared, playit, frp, etc.).
type Provider interface {
	Name() string
	DefaultBinary() string
	BuildCommand(t domain.Tunnel, secret string) (bin string, args []string, env []string, err error)
	ParsePublicAddress(line string, t domain.Tunnel) string
}

var (
	reTryCloudflare = regexp.MustCompile(`https://[a-zA-Z0-9-]+(?:\.[a-zA-Z0-9-]+)*\.trycloudflare\.com`)
	rePlayitAddr    = regexp.MustCompile(`\b[a-zA-Z0-9-]+(?:\.[a-zA-Z0-9-]+)*\.(?:gl\.)?(?:joinmc\.link|at\.ply\.gg|playit\.gg)(?::\d+)?\b`)
	reGenericURL    = regexp.MustCompile(`https?://[a-zA-Z0-9.-]+(?::\d+)?`)
)

// --- Cloudflared Provider ---

type CloudflaredProvider struct{}

func (CloudflaredProvider) Name() string          { return domain.TunnelProviderCloudflared }
func (CloudflaredProvider) DefaultBinary() string { return "cloudflared" }

func (CloudflaredProvider) BuildCommand(t domain.Tunnel, secret string) (string, []string, []string, error) {
	bin := strings.TrimSpace(t.BinaryPath)
	if bin == "" {
		bin = "cloudflared"
	}

	var args []string
	var env []string

	if strings.TrimSpace(secret) != "" {
		// Named Cloudflare Tunnel using token via environment variable to avoid leaking in process args.
		args = []string{"tunnel", "--no-autoupdate", "run"}
		env = append(env, "TUNNEL_TOKEN="+strings.TrimSpace(secret))
	} else {
		if t.LocalPort <= 0 {
			return "", nil, nil, fmt.Errorf("cloudflared quick tunnel requires a positive local_port")
		}
		scheme := "http"
		if t.ServerID != nil && *t.ServerID != "" {
			scheme = "tcp"
		}
		args = []string{"tunnel", "--no-autoupdate", "--url", fmt.Sprintf("%s://127.0.0.1:%d", scheme, t.LocalPort)}
	}

	if len(t.Args) > 0 {
		args = append(args, t.Args...)
	}
	return bin, args, env, nil
}

func (CloudflaredProvider) ParsePublicAddress(line string, t domain.Tunnel) string {
	if match := reTryCloudflare.FindString(line); match != "" {
		return match
	}
	lower := strings.ToLower(line)
	if t.Hostname != "" && (strings.Contains(lower, "registered tunnel connection") || strings.Contains(lower, "connection registered")) {
		return t.Hostname
	}
	return ""
}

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

// --- FRP (frpc) Provider ---

type FRPProvider struct{}

func (FRPProvider) Name() string          { return domain.TunnelProviderFRP }
func (FRPProvider) DefaultBinary() string { return "frpc" }

func (FRPProvider) BuildCommand(t domain.Tunnel, secret string) (string, []string, []string, error) {
	bin := strings.TrimSpace(t.BinaryPath)
	if bin == "" {
		bin = "frpc"
	}

	var env []string
	if strings.TrimSpace(secret) != "" {
		env = append(env, "FRP_TOKEN="+strings.TrimSpace(secret))
	}

	hasConfigFlag := false
	for _, a := range t.Args {
		if a == "-c" || a == "--config" || strings.HasPrefix(a, "--config=") {
			hasConfigFlag = true
			break
		}
	}

	if hasConfigFlag {
		args := append([]string(nil), t.Args...)
		return bin, args, env, nil
	}

	if t.LocalPort <= 0 {
		return "", nil, nil, fmt.Errorf("frp tunnel requires a positive local_port or -c config argument")
	}

	proto := "http"
	if t.ServerID != nil && *t.ServerID != "" {
		proto = "tcp"
	}

	proxyName := strings.TrimSpace(t.Name)
	if proxyName == "" {
		proxyName = t.ID
	}
	proxyName = strings.ReplaceAll(proxyName, " ", "-")

	args := []string{proto, "-n", proxyName, "-l", strconv.Itoa(t.LocalPort)}
	if strings.TrimSpace(t.Hostname) != "" {
		args = append(args, "-s", strings.TrimSpace(t.Hostname))
	}
	if len(t.Args) > 0 {
		args = append(args, t.Args...)
	}
	return bin, args, env, nil
}

func (FRPProvider) ParsePublicAddress(line string, t domain.Tunnel) string {
	lower := strings.ToLower(line)
	if strings.Contains(lower, "start proxy success") || strings.Contains(lower, "proxy added") {
		if strings.TrimSpace(t.Hostname) != "" {
			return strings.TrimSpace(t.Hostname)
		}
	}
	if strings.Contains(lower, "public") || strings.Contains(lower, "remote") {
		if match := reGenericURL.FindString(line); match != "" {
			return match
		}
	}
	return ""
}
