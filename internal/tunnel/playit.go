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
	"net"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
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

// PlayitAgentTunnel models an allocated tunnel returned by /v1/agents/rundata.
type PlayitAgentTunnel struct {
	ID             string `json:"id"`
	Name           string `json:"name,omitempty"`
	Proto          string `json:"proto"`
	LocalIP        string `json:"local_ip"`
	LocalPort      int    `json:"local_port"`
	TunnelType     string `json:"tunnel_type,omitempty"`
	DisplayAddress string `json:"display_address,omitempty"`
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

type playitRunDataV1 struct {
	AgentID     string              `json:"agent_id"`
	Tunnels     []playitTunnelV1    `json:"tunnels"`
	Pending     []json.RawMessage   `json:"pending,omitempty"`
	Permissions *playitPermissionsV1 `json:"permissions,omitempty"`
}

type playitPermissionsV1 struct {
	IsSelfManaged bool   `json:"is_self_managed"`
	HasPremium    bool   `json:"has_premium"`
	AccountStatus string `json:"account_status"`
}

type playitTunnelV1 struct {
	ID             string `json:"id"`
	Name           string `json:"name,omitempty"`
	DisplayAddress string `json:"display_address"`
	PortType       string `json:"port_type"`
	PortCount      int    `json:"port_count"`
	TunnelType     string `json:"tunnel_type,omitempty"`
	AgentConfig    struct {
		Fields []struct {
			Name  string `json:"name"`
			Value string `json:"value"`
		} `json:"fields"`
	} `json:"agent_config"`
}

// GetRunData returns the Playit agent ID and currently allocated tunnels via POST /v1/agents/rundata.
func (c *PlayitClient) GetRunData(ctx context.Context, secret string) (*PlayitRunData, error) {
	var raw playitRunDataV1
	if err := c.callJSON(ctx, "/v1/agents/rundata", secret, struct{}{}, &raw); err != nil {
		return nil, err
	}
	data := &PlayitRunData{
		AgentID:   raw.AgentID,
		AgentType: "self-managed",
		Pending:   raw.Pending,
		Tunnels:   make([]PlayitAgentTunnel, 0, len(raw.Tunnels)),
	}
	if raw.Permissions != nil {
		data.AccountStatus = raw.Permissions.AccountStatus
	}
	for _, vt := range raw.Tunnels {
		t := PlayitAgentTunnel{
			ID:             vt.ID,
			Name:           vt.Name,
			Proto:          vt.PortType,
			TunnelType:     vt.TunnelType,
			DisplayAddress: strings.TrimSpace(vt.DisplayAddress),
		}
		for _, field := range vt.AgentConfig.Fields {
			switch field.Name {
			case "local_ip":
				t.LocalIP = strings.TrimSpace(field.Value)
			case "local_port":
				if p, err := strconv.Atoi(strings.TrimSpace(field.Value)); err == nil && p > 0 {
					t.LocalPort = p
				}
			}
		}
		if t.DisplayAddress != "" {
			if host, portStr, err := net.SplitHostPort(t.DisplayAddress); err == nil {
				t.AssignedDomain = host
				if p, convErr := strconv.Atoi(portStr); convErr == nil && p > 0 {
					t.Port.From = p
					t.Port.To = p + max(vt.PortCount, 1)
				}
			} else {
				t.AssignedDomain = t.DisplayAddress
			}
		}
		data.Tunnels = append(data.Tunnels, t)
	}
	return data, nil
}

// ResolvePublicAddress queries /v1/agents/rundata for the active Playit public address.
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

// AllocatedAddress returns the raw assigned host and allocated port (used for UDP NAT mapping).
func (t PlayitAgentTunnel) AllocatedAddress() string {
	if addr := strings.TrimSpace(t.DisplayAddress); addr != "" {
		return addr
	}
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
	if t.Port.From > 0 {
		return fmt.Sprintf("%s:%d", host, t.Port.From)
	}
	return host
}

// PublicAddress formats the playable host/port for an allocated Playit tunnel.
func (t PlayitAgentTunnel) PublicAddress() string {
	host := strings.TrimSpace(t.CustomDomain)
	if host == "" {
		host = strings.TrimSpace(t.AssignedDomain)
	}
	if host == "" && strings.TrimSpace(t.DisplayAddress) != "" {
		if parsedHost, _, err := net.SplitHostPort(strings.TrimSpace(t.DisplayAddress)); err == nil {
			host = parsedHost
		} else {
			host = strings.TrimSpace(t.DisplayAddress)
		}
	}
	if host == "" {
		return ""
	}
	// Playit .joinmc.link domains include SRV records for Java TCP connections.
	if strings.EqualFold(t.Proto, "tcp") && strings.HasSuffix(strings.ToLower(host), ".joinmc.link") {
		return host
	}
	// Playit NetherNet-with-signaling tunnels proxy HTTP signaling on port 19132 by hostname
	// while forwarding UDP gameplay on the allocated port.
	if strings.EqualFold(t.TunnelType, "nethernet-with-signaling") && net.ParseIP(host) == nil {
		return fmt.Sprintf("%s:19132", host)
	}
	if strings.Contains(host, ":") {
		return host
	}
	if t.Port.From > 0 {
		return fmt.Sprintf("%s:%d", host, t.Port.From)
	}
	return host
}

// EnsureTunnel finds an existing matching Playit tunnel for localPort or creates one via POST /v1/tunnels/create.
func (c *PlayitClient) EnsureTunnel(ctx context.Context, secret string, localPort int, proto string, name string) (*PlayitAgentTunnel, error) {
	if localPort <= 0 {
		localPort = 25565
	}
	proto = strings.ToLower(strings.TrimSpace(proto))
	if proto != "udp" && proto != "both" {
		proto = "tcp"
	}
	tunnelType := "minecraft-java"
	if proto == "udp" {
		tunnelType = "minecraft-bedrock"
	} else if proto == "both" {
		tunnelType = "nethernet-with-signaling"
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

	cleanName := strings.TrimSpace(name)
	if cleanName == "" {
		cleanName = fmt.Sprintf("Server %d", localPort)
	} else if len([]rune(cleanName)) < 3 {
		cleanName = "Server " + cleanName
	}

	fields := []map[string]string{
		{"name": "local_ip", "value": "127.0.0.1"},
		{"name": "local_port", "value": strconv.Itoa(localPort)},
	}
	if tunnelType == "nethernet-with-signaling" {
		fields = append(fields, map[string]string{
			"name":  "route_udp_to_outgoing_ip4",
			"value": "true",
		})
	}
	createReq := map[string]any{
		"name": cleanName,
		"protocol": map[string]any{
			"type":    "tunnel-type",
			"details": tunnelType,
		},
		"origin": map[string]any{
			"type": "agent",
			"data": map[string]any{
				"agent_id": runData.AgentID,
				"config": map[string]any{
					"fields": fields,
				},
			},
		},
		"endpoint": map[string]any{
			"type": "region",
			"details": map[string]any{
				"region": "global",
				"port":   nil,
			},
		},
		"enabled": true,
	}

	var created struct {
		ID string `json:"id"`
	}
	if err := c.callJSON(ctx, "/v1/tunnels/create", secret, createReq, &created); err != nil {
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
