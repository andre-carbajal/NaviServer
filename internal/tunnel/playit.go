package tunnel

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"naviserver/internal/logging"
)

const (
	DefaultPlayitAPIBase      = "https://api.playit.gg"
	DefaultPlayitWebBase      = "https://playit.gg"
	DefaultPlayitReleasesBase = "https://github.com/playit-cloud/playit-agent/releases"
)

// Playit claim states returned by POST /claim/setup.
const (
	PlayitClaimWaitingVisit  = "WaitingForUserVisit"
	PlayitClaimWaitingUser   = "WaitingForUser"
	PlayitClaimUserAccepted  = "UserAccepted"
	PlayitClaimUserRejected  = "UserRejected"
	maxPlayitDownloadBytes   = 150 << 20 // 150 MiB safety limit
	maxPlayitResponseBytes   = 2 << 20   // 2 MiB JSON limit
	playitTunnelPollAttempts = 10
	playitTunnelPollInterval = time.Second
)

// PlayitClaimSession represents an active browser claim session for playit.gg.
type PlayitClaimSession struct {
	Code     string `json:"code"`
	ClaimURL string `json:"claim_url"`
	Status   string `json:"status"`
}

// PlayitAgentTunnel models an allocated tunnel returned by /agents/rundata.
type PlayitAgentTunnel struct {
	ID             string `json:"id"`
	Name           string `json:"name,omitempty"`
	Proto          string `json:"proto"`
	LocalIP        string `json:"local_ip"`
	LocalPort      int    `json:"local_port"`
	TunnelType     string `json:"tunnel_type,omitempty"`
	AssignedDomain string `json:"assigned_domain"`
	CustomDomain   string `json:"custom_domain,omitempty"`
	Port           struct {
		From int `json:"from"`
		To   int `json:"to"`
	} `json:"port"`
}

// PlayitRunData represents the agent's current registration and tunnels.
type PlayitRunData struct {
	AgentID       string              `json:"agent_id"`
	AgentType     string              `json:"agent_type"`
	AccountStatus string              `json:"account_status"`
	Tunnels       []PlayitAgentTunnel `json:"tunnels"`
	Pending       []json.RawMessage   `json:"pending,omitempty"`
}

// PlayitBinaryStatus reports whether a playit agent executable is available on this host.
type PlayitBinaryStatus struct {
	Installed         bool   `json:"installed"`
	BinaryPath        string `json:"binary_path,omitempty"`
	PlatformSupported bool   `json:"platform_supported"`
	OS                string `json:"os"`
	Arch              string `json:"arch"`
}

// PlayitClient talks to api.playit.gg and downloads official playit-agent binaries.
type PlayitClient struct {
	APIBase      string
	WebBase      string
	ReleasesBase string
	HTTPClient   *http.Client
}

// NewPlayitClient creates a PlayitClient pointing to the official Playit endpoints.
func NewPlayitClient() *PlayitClient {
	return &PlayitClient{
		APIBase:      DefaultPlayitAPIBase,
		WebBase:      DefaultPlayitWebBase,
		ReleasesBase: DefaultPlayitReleasesBase,
		HTTPClient:   &http.Client{Timeout: 30 * time.Second},
	}
}

func (c *PlayitClient) httpClient() *http.Client {
	if c != nil && c.HTTPClient != nil {
		return c.HTTPClient
	}
	return &http.Client{Timeout: 30 * time.Second}
}

func (c *PlayitClient) apiBase() string {
	if c != nil && strings.TrimSpace(c.APIBase) != "" {
		return strings.TrimRight(strings.TrimSpace(c.APIBase), "/")
	}
	return DefaultPlayitAPIBase
}

func (c *PlayitClient) webBase() string {
	if c != nil && strings.TrimSpace(c.WebBase) != "" {
		return strings.TrimRight(strings.TrimSpace(c.WebBase), "/")
	}
	return DefaultPlayitWebBase
}

func (c *PlayitClient) releasesBase() string {
	if c != nil && strings.TrimSpace(c.ReleasesBase) != "" {
		return strings.TrimRight(strings.TrimSpace(c.ReleasesBase), "/")
	}
	return DefaultPlayitReleasesBase
}

type playitEnvelope struct {
	Status string          `json:"status"`
	Data   json.RawMessage `json:"data"`
}

func (c *PlayitClient) callJSON(ctx context.Context, path string, secret string, reqBody any, out any) error {
	var bodyReader io.Reader
	if reqBody != nil {
		raw, err := json.Marshal(reqBody)
		if err != nil {
			return err
		}
		bodyReader = bytes.NewReader(raw)
	} else {
		bodyReader = strings.NewReader("{}")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.apiBase()+path, bodyReader)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if strings.TrimSpace(secret) != "" {
		req.Header.Set("Authorization", "agent-key "+strings.TrimSpace(secret))
	}

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	rawResp, err := io.ReadAll(io.LimitReader(resp.Body, maxPlayitResponseBytes))
	if err != nil {
		return err
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		return errors.New("playit API rate limit reached; please wait a moment")
	}
	if resp.StatusCode >= 400 {
		return fmt.Errorf("playit API returned HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(rawResp)))
	}

	var env playitEnvelope
	if err := json.Unmarshal(rawResp, &env); err != nil {
		return fmt.Errorf("invalid playit API response: %w", err)
	}
	if env.Status != "success" {
		detail := strings.Trim(strings.TrimSpace(string(env.Data)), `"`)
		if detail == "" {
			detail = env.Status
		}
		return fmt.Errorf("playit API %s: %s", env.Status, detail)
	}
	if out != nil && len(env.Data) > 0 {
		if err := json.Unmarshal(env.Data, out); err != nil {
			return fmt.Errorf("decode playit response data: %w", err)
		}
	}
	return nil
}

// GenerateClaimCode creates a 10-character lowercase hex claim code matching playit-cli.
func GenerateClaimCode() (string, error) {
	var buf [5]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf[:]), nil
}

// StartClaim registers a new Playit claim session and returns the browser authorization URL.
func (c *PlayitClient) StartClaim(ctx context.Context) (*PlayitClaimSession, error) {
	code, err := GenerateClaimCode()
	if err != nil {
		return nil, err
	}
	status, err := c.SetupClaim(ctx, code)
	if err != nil {
		return nil, err
	}
	return &PlayitClaimSession{
		Code:     code,
		ClaimURL: fmt.Sprintf("%s/claim/%s", c.webBase(), code),
		Status:   status,
	}, nil
}

// SetupClaim checks or initializes the claim session state via POST /claim/setup.
func (c *PlayitClient) SetupClaim(ctx context.Context, code string) (string, error) {
	cleanCode := strings.TrimSpace(code)
	if cleanCode == "" {
		return "", errors.New("claim code is required")
	}
	payload := map[string]string{
		"code":       cleanCode,
		"agent_type": "self-managed",
		"version":    "0.16.4",
	}
	var status string
	if err := c.callJSON(ctx, "/claim/setup", "", payload, &status); err != nil {
		return "", err
	}
	return status, nil
}

// ExchangeClaim trades an accepted claim code for a permanent agent secret key.
func (c *PlayitClient) ExchangeClaim(ctx context.Context, code string) (string, error) {
	cleanCode := strings.TrimSpace(code)
	if cleanCode == "" {
		return "", errors.New("claim code is required")
	}
	var out struct {
		SecretKey string `json:"secret_key"`
	}
	if err := c.callJSON(ctx, "/claim/exchange", "", map[string]string{"code": cleanCode}, &out); err != nil {
		return "", err
	}
	if strings.TrimSpace(out.SecretKey) == "" {
		return "", errors.New("playit API returned an empty secret key")
	}
	return strings.TrimSpace(out.SecretKey), nil
}

// GetRunData returns the Playit agent ID and currently allocated tunnels.
func (c *PlayitClient) GetRunData(ctx context.Context, secret string) (*PlayitRunData, error) {
	var data PlayitRunData
	if err := c.callJSON(ctx, "/agents/rundata", secret, struct{}{}, &data); err != nil {
		return nil, err
	}
	return &data, nil
}

// ResolvePublicAddress queries /agents/rundata for the active Playit public address.
func (c *PlayitClient) ResolvePublicAddress(ctx context.Context, secret string, localPort int) (string, error) {
	if strings.TrimSpace(secret) == "" {
		return "", nil
	}
	rd, err := c.GetRunData(ctx, secret)
	if err != nil {
		return "", err
	}
	var fallback string
	for _, t := range rd.Tunnels {
		addr := t.PublicAddress()
		if addr == "" {
			continue
		}
		if localPort > 0 && t.LocalPort == localPort {
			return addr, nil
		}
		if fallback == "" {
			fallback = addr
		}
	}
	return fallback, nil
}

// PublicAddress formats the playable host/port for an allocated Playit tunnel.
func (t PlayitAgentTunnel) PublicAddress() string {
	host := strings.TrimSpace(t.CustomDomain)
	if host == "" {
		host = strings.TrimSpace(t.AssignedDomain)
	}
	if host == "" {
		return ""
	}
	if strings.Contains(host, ":") {
		return host
	}
	// Playit .joinmc.link domains include SRV records for Java TCP connections.
	if strings.EqualFold(t.Proto, "tcp") && strings.HasSuffix(strings.ToLower(host), ".joinmc.link") {
		return host
	}
	if t.Port.From > 0 {
		return fmt.Sprintf("%s:%d", host, t.Port.From)
	}
	return host
}

// EnsureTunnel finds an existing matching Playit tunnel for localPort or creates one on the agent.
func (c *PlayitClient) EnsureTunnel(ctx context.Context, secret string, localPort int, proto string, name string) (*PlayitAgentTunnel, error) {
	if localPort <= 0 {
		localPort = 25565
	}
	proto = strings.ToLower(strings.TrimSpace(proto))
	if proto != "udp" && proto != "both" {
		proto = "tcp"
	}
	tunnelType := "minecraft-java"
	portCount := 1
	if proto == "udp" {
		tunnelType = "minecraft-bedrock"
	} else if proto == "both" {
		tunnelType = "nethernet-with-signaling"
		portCount = 1
	}

	runData, err := c.GetRunData(ctx, secret)
	if err != nil {
		return nil, err
	}
	for i := range runData.Tunnels {
		t := &runData.Tunnels[i]
		if t.LocalPort == localPort && (t.Proto == "" || strings.EqualFold(t.Proto, proto)) {
			return t, nil
		}
	}

	if strings.TrimSpace(runData.AgentID) == "" {
		return nil, errors.New("playit agent_id missing from rundata")
	}

	origin := map[string]any{
		"type": "agent",
		"data": map[string]any{
			"agent_id":   runData.AgentID,
			"local_ip":   "127.0.0.1",
			"local_port": localPort,
		},
	}
	createReq := map[string]any{
		"port_type":  proto,
		"port_count": portCount,
		"enabled":    true,
		"origin":     origin,
	}
	if cleanName := strings.TrimSpace(name); cleanName != "" {
		if len([]rune(cleanName)) < 3 {
			cleanName = "Server " + cleanName
		}
		createReq["name"] = cleanName
	}
	if tunnelType != "" {
		createReq["tunnel_type"] = tunnelType
	} else {
		createReq["tunnel_description"] = "Minecraft Bedrock Dedicated Server (NetherNet TCP+UDP)"
	}

	var created struct {
		ID string `json:"id"`
	}
	if err := c.callJSON(ctx, "/tunnels/create", secret, createReq, &created); err != nil {
		return nil, err
	}

	for attempt := 0; attempt < playitTunnelPollAttempts; attempt++ {
		rd, err := c.GetRunData(ctx, secret)
		if err == nil {
			for i := range rd.Tunnels {
				t := &rd.Tunnels[i]
				if (created.ID != "" && t.ID == created.ID) || t.LocalPort == localPort {
					if t.PublicAddress() != "" {
						return t, nil
					}
				}
			}
		}
		if attempt == playitTunnelPollAttempts-1 {
			break
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(playitTunnelPollInterval):
		}
	}

	return &PlayitAgentTunnel{
		ID:        created.ID,
		Proto:     proto,
		LocalIP:   "127.0.0.1",
		LocalPort: localPort,
	}, nil
}

// DeleteTunnel deletes an allocated Playit tunnel on the agent via POST /tunnels/delete.
func (c *PlayitClient) DeleteTunnel(ctx context.Context, secret string, tunnelID string) error {
	cleanID := strings.TrimSpace(tunnelID)
	if cleanID == "" {
		return errors.New("tunnel_id is required")
	}
	return c.callJSON(ctx, "/tunnels/delete", secret, map[string]string{
		"tunnel_id": cleanID,
	}, nil)
}

// playitBinaryAssetName returns the official GitHub release asset filename for goos/goarch.
func playitBinaryAssetName(goos, goarch string) (assetName string, archive bool, ok bool) {
	switch goos {
	case "linux":
		switch goarch {
		case "amd64":
			return "playit-linux-amd64", false, true
		case "arm64":
			return "playit-linux-aarch64", false, true
		}
	case "windows":
		if goarch == "amd64" {
			return "playitd-windows-x86_64.exe", false, true
		}
	case "darwin":
		if goarch == "amd64" || goarch == "arm64" {
			return "playit-macos-universal.tar.gz", true, true
		}
	}
	return "", false, false
}

// ManagedPlayitBinaryPath returns where NaviServer stores a managed playitd binary.
func ManagedPlayitBinaryPath(dataDir, goos string) string {
	if strings.TrimSpace(dataDir) == "" {
		return ""
	}
	name := "playitd"
	if goos == "windows" {
		name = "playitd.exe"
	}
	return filepath.Join(dataDir, "bin", name)
}

// DetectPlayitBinary resolves a configured, managed, or PATH-installed Playit binary.
func DetectPlayitBinary(customPath, dataDir string) PlayitBinaryStatus {
	_, _, supported := playitBinaryAssetName(runtime.GOOS, runtime.GOARCH)
	status := PlayitBinaryStatus{
		PlatformSupported: supported,
		OS:                runtime.GOOS,
		Arch:              runtime.GOARCH,
	}

	if custom := strings.TrimSpace(customPath); custom != "" {
		if info, err := os.Stat(custom); err == nil && !info.IsDir() {
			status.Installed = true
			status.BinaryPath = custom
			return status
		}
		if resolved, err := exec.LookPath(custom); err == nil {
			status.Installed = true
			status.BinaryPath = resolved
			return status
		}
	}

	if managed := ManagedPlayitBinaryPath(dataDir, runtime.GOOS); managed != "" {
		if info, err := os.Stat(managed); err == nil && !info.IsDir() {
			status.Installed = true
			status.BinaryPath = managed
			return status
		}
	}

	for _, candidate := range []string{"playitd", "playit"} {
		if resolved, err := exec.LookPath(candidate); err == nil {
			status.Installed = true
			status.BinaryPath = resolved
			return status
		}
	}

	return status
}

// InstallPlayitBinary downloads the latest official playitd binary into dataDir/bin.
func (c *PlayitClient) InstallPlayitBinary(ctx context.Context, dataDir string) (string, error) {
	if strings.TrimSpace(dataDir) == "" {
		return "", errors.New("data directory is required to install playitd")
	}
	assetName, isTarGz, supported := playitBinaryAssetName(runtime.GOOS, runtime.GOARCH)
	if !supported {
		return "", fmt.Errorf("official playit agent binary download is not available for %s/%s", runtime.GOOS, runtime.GOARCH)
	}

	downloadURL, err := c.resolveLatestAssetURL(ctx, assetName)
	if err != nil {
		logging.Component("tunnel").Error("failed to resolve latest Playit.gg release", "asset", assetName, "error", err)
		return "", err
	}
	logging.Component("tunnel").Info("downloading Playit.gg agent binary", "asset", assetName, "os", runtime.GOOS, "arch", runtime.GOARCH)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL, nil)
	if err != nil {
		return "", err
	}
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("download %s failed with HTTP %d", assetName, resp.StatusCode)
	}

	destPath := ManagedPlayitBinaryPath(dataDir, runtime.GOOS)
	if err := os.MkdirAll(filepath.Dir(destPath), 0755); err != nil {
		return "", err
	}

	tmpFile, err := os.CreateTemp(filepath.Dir(destPath), "playitd-*")
	if err != nil {
		return "", err
	}
	tmpPath := tmpFile.Name()
	cleanupTmp := true
	defer func() {
		_ = tmpFile.Close()
		if cleanupTmp {
			_ = os.Remove(tmpPath)
		}
	}()

	limited := io.LimitReader(resp.Body, maxPlayitDownloadBytes)
	if isTarGz {
		if err := extractPlayitdFromTarGz(limited, tmpFile); err != nil {
			return "", err
		}
	} else {
		if _, err := io.Copy(tmpFile, limited); err != nil {
			return "", err
		}
	}

	if err := tmpFile.Close(); err != nil {
		return "", err
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(tmpPath, 0700); err != nil {
			return "", err
		}
	}
	if err := os.Rename(tmpPath, destPath); err != nil {
		return "", err
	}
	cleanupTmp = false
	logging.Component("tunnel").Info("Playit.gg agent binary installed", "path", destPath)
	return destPath, nil
}

func (c *PlayitClient) resolveLatestAssetURL(ctx context.Context, assetName string) (string, error) {
	base := c.releasesBase()
	// Allow direct test/mock release bases that do not implement GitHub /latest redirects.
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/latest", nil)
	if err != nil {
		return "", err
	}
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return "", err
	}
	_ = resp.Body.Close()
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("failed to resolve latest playit release (HTTP %d)", resp.StatusCode)
	}
	finalURL := resp.Request.URL.String()
	tag := path.Base(strings.TrimRight(finalURL, "/"))
	if tag == "" || tag == "latest" {
		return "", fmt.Errorf("could not determine latest playit release tag from %q", finalURL)
	}
	return fmt.Sprintf("%s/download/%s/%s", base, tag, assetName), nil
}

func extractPlayitdFromTarGz(r io.Reader, dst io.Writer) error {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return err
	}
	defer func() { _ = gz.Close() }()

	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}
		if path.Base(hdr.Name) == "playitd" {
			if _, err := io.Copy(dst, io.LimitReader(tr, maxPlayitDownloadBytes)); err != nil {
				return err
			}
			return nil
		}
	}
	return errors.New("playitd binary not found inside macOS release archive")
}
