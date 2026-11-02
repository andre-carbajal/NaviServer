// Package bedrock implements native BDS execution without a JVM dependency.
package bedrock

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	sdk "github.com/andre-carbajal/NaviServer/plugin-sdk"
	"naviserver/internal/gameplugins/iconassets"
)

var PluginVersion = "1.0.0"

const ID = "minecraft-bedrock"
const CatalogURL = "https://raw.githubusercontent.com/EndstoneMC/bedrock-server-data/v2/versions.json"

const (
	maxCatalogBytes    = 1 << 20
	maxMetadataBytes   = 32 << 10
	maxArtifactBytes   = 1 << 30
	maxCatalogVersions = 2048
)

var releaseVersionPattern = regexp.MustCompile(`^[0-9]{1,3}\.[0-9]{1,3}\.[0-9]{1,3}$`)
var previewVersionPattern = regexp.MustCompile(`^[0-9]{1,3}\.[0-9]{1,3}\.[0-9]{1,3}-preview\.[0-9]{1,3}$`)

// Adapter permits provider-free tests without exposing artifact URL overrides to users.
type Adapter struct {
	Client                                      *http.Client
	MetadataURL                                 string
	OS, Arch, Distribution, DistributionVersion string
	AllowTestHTTP                               bool
}

func New() *Adapter {
	a := &Adapter{Client: &http.Client{Timeout: 5 * time.Minute}, MetadataURL: CatalogURL, OS: runtime.GOOS, Arch: runtime.GOARCH}
	if b, e := os.ReadFile("/etc/os-release"); e == nil {
		for _, l := range strings.Split(string(b), "\n") {
			kv := strings.SplitN(l, "=", 2)
			if len(kv) != 2 {
				continue
			}
			v := strings.Trim(kv[1], `"`)
			if kv[0] == "ID" {
				a.Distribution = v
			}
			if kv[0] == "VERSION_ID" {
				a.DistributionVersion = v
			}
		}
	}
	return a
}
func Manifest() sdk.Manifest {
	return sdk.Manifest{
		SchemaVersion: 1, ID: ID, Name: "Minecraft Bedrock", Version: PluginVersion,
		NaviServerRange: ">=0.0.0", ProtocolMajor: 1, EntryPoint: entryPoint(),
		Icon:       "assets/" + iconassets.Bedrock,
		UI:         []sdk.UIContribution{{ID: "create-bedrock", Title: "Minecraft Bedrock", Scope: "create", TypeID: ID, Path: "create.html", Operations: []string{"create.options"}}},
		Operations: []sdk.OperationDescriptor{{Method: "create.options", Scope: "create", Permission: "admin"}},
		Platforms:  []sdk.Platform{{OS: "linux", Arch: "amd64", Distribution: "ubuntu", MinVersion: "22.04"}},
		Types: []sdk.ServerType{{
			ID: ID, Name: "Minecraft Bedrock", Capabilities: sdk.Capabilities{Console: true, Files: true, Backups: true},
			// NetherNet opens one UDP gameplay port per player slot; this
			// contiguous allocation deliberately tracks max-players.
			PortAllocations: []sdk.PortAllocation{
				{Name: "signaling", Protocol: "tcp", ConfigKey: "server-port", HostConfigKey: "server-ip", When: map[string]any{"transport": "nethernet"}, Primary: true},
				{Name: "gameplay-0", Protocol: "udp", ConfigKey: "server-udp-ports", CountConfigKey: "max-players", HostConfigKey: "server-ip", When: map[string]any{"transport": "nethernet"}},
				{Name: "game-ipv4", Protocol: "udp", ConfigKey: "server-port", Host: "0.0.0.0", When: map[string]any{"transport": "raknet"}, Primary: true},
				{Name: "game-ipv6", Protocol: "udp", ConfigKey: "server-portv6", Host: "::", When: map[string]any{"transport": "raknet"}},
				{Name: "lan-ipv4", Protocol: "udp", Host: "0.0.0.0", Port: 19132, When: map[string]any{"transport": "raknet", "enable-lan-visibility": true}},
				{Name: "lan-ipv6", Protocol: "udp", Host: "::", Port: 19133, When: map[string]any{"transport": "raknet", "enable-lan-visibility": true}},
			},
			Configuration: sdk.Schema{Type: "object", Properties: map[string]sdk.Schema{
				"transport":             {Type: "string", Default: "nethernet", Enum: []any{"nethernet", "raknet"}},
				"server-ip":             {Type: "string", Default: ""},
				"server-udp-ports":      {Type: "string", Default: "19133-19142", Description: "Automatically allocated local UDP gameplay range for NetherNet (one port per max-player slot); NAT providers may translate it."},
				"server-name":           {Type: "string", Default: "Dedicated Server"},
				"gamemode":              {Type: "string", Default: "survival", Enum: []any{"survival", "creative", "adventure"}},
				"difficulty":            {Type: "string", Default: "easy", Enum: []any{"peaceful", "easy", "normal", "hard"}},
				"server-port":           {Type: "integer", Default: 19132},
				"server-portv6":         {Type: "integer", Default: 19133},
				"enable-lan-visibility": {Type: "boolean", Default: false},
				"level-name":            {Type: "string", Default: "Bedrock level"},
				"max-players":           {Type: "integer", Default: 10},
				"online-mode":           {Type: "boolean", Default: true},
				"allow-list":            {Type: "boolean", Default: false},
				"allow-cheats":          {Type: "boolean", Default: false},
				"includeSnapshots":      {Type: "boolean", Default: false},
			}},
		}},
	}
}
func requirements() []sdk.ConsentRequirement {
	return []sdk.ConsentRequirement{{ID: "minecraft-eula", Title: "Minecraft EULA", URL: "https://www.minecraft.net/en-us/eula", Version: "current"}, {ID: "minecraft-privacy", Title: "Minecraft Privacy Policy", URL: "https://privacy.microsoft.com/privacystatement", Version: "current"}}
}
func accepted(c sdk.ServerContext) bool {
	for _, q := range requirements() {
		found := false
		for _, r := range c.Consent {
			if r.ID == q.ID && r.Version == q.Version && r.UserID != "" && r.AcceptedAt != "" {
				found = true
			}
		}
		if !found {
			return false
		}
	}
	return true
}
func (a *Adapter) host() error {
	if a.Arch != "amd64" {
		return &sdk.RPCError{Code: sdk.RPCCodeUnsupportedHost, Message: "BDS requires an x86_64 host"}
	}
	if a.OS == "windows" {
		return nil
	}
	if a.OS != "linux" || a.Distribution != "ubuntu" {
		return &sdk.RPCError{Code: sdk.RPCCodeUnsupportedHost, Message: "BDS requires Windows or Ubuntu 22.04+; this host is unsupported"}
	}
	v, err := strconv.ParseFloat(a.DistributionVersion, 64)
	if err != nil || v < 22.04 {
		return &sdk.RPCError{Code: sdk.RPCCodeUnsupportedHost, Message: "BDS requires Ubuntu 22.04 or newer"}
	}
	return nil
}
func configuration(c sdk.ServerContext) (map[string]any, error) {
	out := map[string]any{}
	for k, s := range Manifest().Types[0].Configuration.Properties {
		out[k] = s.Default
	}
	for k, v := range c.Configuration {
		if _, ok := out[k]; !ok {
			return nil, fmt.Errorf("unsupported Bedrock setting %s", k)
		}
		out[k] = v
	}
	if c.Port != 0 {
		if _, ok := c.Configuration["server-port"]; !ok {
			out["server-port"] = c.Port
		}
	}
	for k, s := range Manifest().Types[0].Configuration.Properties {
		v := out[k]
		switch s.Type {
		case "integer":
			n, ok := v.(int)
			if !ok {
				f, yes := v.(float64)
				if !yes || f != float64(int(f)) {
					return nil, fmt.Errorf("%s must be integer", k)
				}
				n = int(f)
			}
			if n < 1 || (strings.HasPrefix(k, "server-port") && n > 65535) {
				return nil, fmt.Errorf("invalid %s", k)
			}
			out[k] = n
		case "boolean":
			if _, ok := v.(bool); !ok {
				return nil, fmt.Errorf("%s must be boolean", k)
			}
		case "string":
			str, ok := v.(string)
			if !ok || strings.ContainsAny(str, "\r\n") {
				return nil, fmt.Errorf("invalid %s", k)
			}
			if len(s.Enum) > 0 {
				valid := false
				for _, e := range s.Enum {
					if str == e {
						valid = true
					}
				}
				if !valid {
					return nil, fmt.Errorf("invalid %s", k)
				}
			}
		}
	}
	level := out["level-name"].(string)
	if level == "" || level == "." || level == ".." || strings.ContainsAny(level, "/\\\x00") {
		return nil, errors.New("level-name must be a single directory name")
	}
	if strings.Contains(out["server-name"].(string), ";") {
		return nil, errors.New("server-name cannot contain semicolon")
	}
	if ip := out["server-ip"].(string); ip != "" && net.ParseIP(ip) == nil {
		return nil, errors.New("server-ip must be an IPv4 or IPv6 literal")
	}
	if out["transport"] == "nethernet" {
		if _, err := udpRanges(out["server-udp-ports"].(string)); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func reportProgress(ctx context.Context, c sdk.ServerContext, percent float64, message string) {
	if c.OperationID != "" {
		_ = sdk.ReportProgress(ctx, sdk.Progress{OperationID: c.OperationID, Percent: percent, Message: message})
	}
}

func endpoints(conf map[string]any) []sdk.Endpoint {
	if conf["transport"] == "nethernet" {
		host := conf["server-ip"].(string)
		out := []sdk.Endpoint{{Name: "signaling", Protocol: "tcp", Host: host, Port: conf["server-port"].(int)}}
		ranges, _ := udpRanges(conf["server-udp-ports"].(string))
		for i, r := range ranges {
			end := r[1]
			if end == r[0] {
				end = 0
			}
			out = append(out, sdk.Endpoint{Name: fmt.Sprintf("gameplay-%d", i), Protocol: "udp", Host: host, Port: r[0], PortEnd: end})
		}

		return out
	}
	a, b := conf["server-port"].(int), conf["server-portv6"].(int)
	out := []sdk.Endpoint{{Name: "game-ipv4", Protocol: "udp", Host: "0.0.0.0", Port: a}, {Name: "game-ipv6", Protocol: "udp", Host: "::", Port: b}}
	if conf["enable-lan-visibility"] == true {
		if a != 19132 {
			out = append(out, sdk.Endpoint{Name: "lan-ipv4", Protocol: "udp", Host: "0.0.0.0", Port: 19132})
		}
		if b != 19133 {
			out = append(out, sdk.Endpoint{Name: "lan-ipv6", Protocol: "udp", Host: "::", Port: 19133})
		}
	}
	return out
}
func executable(goos string) string {
	if goos == "windows" {
		return "bedrock_server.exe"
	}
	return "bedrock_server"
}
func Handle(ctx context.Context, m string, p json.RawMessage) (any, error) {
	return New().Handle(ctx, m, p)
}
func (a *Adapter) Handle(ctx context.Context, m string, p json.RawMessage) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if m == "create.options" {
		var request struct {
			TypeID string `json:"typeId"`
			Params struct {
				IncludeSnapshots bool `json:"includeSnapshots"`
			} `json:"params"`
		}
		if err := json.Unmarshal(p, &request); err != nil {
			return nil, err
		}
		if request.TypeID != ID {
			return nil, errors.New("invalid creation type")
		}
		catalog, err := a.catalog(ctx)
		if err != nil {
			return nil, err
		}
		versions := append([]string(nil), catalog.Release.Versions...)
		if request.Params.IncludeSnapshots {
			versions = append(versions, catalog.Preview.Versions...)
		}
		return map[string]any{"versions": versions}, nil
	}
	switch m {
	case "restore.prepare":
		var restore sdk.RestoreContext
		if err := json.Unmarshal(p, &restore); err != nil {
			return nil, err
		}
		return prepareRestore(restore)
	case "handshake":
		return Manifest(), nil
	case "reconcile":
		return map[string]bool{"ack": true}, nil
	case "consent.requirements":
		return requirements(), nil
	case "metrics":
		return sdk.Metrics{}, nil
	}
	var c sdk.ServerContext
	if err := json.Unmarshal(p, &c); err != nil {
		return nil, err
	}
	conf, err := configuration(c)
	if err != nil {
		return nil, err
	}
	switch m {
	case "configuration.validate":
		return conf, nil
	case "configuration.apply":
		if err := applyProperties(c.Directory, conf); err != nil {
			return nil, err
		}
		return conf, nil
	case "backup.policy":
		return sdk.BackupPolicy{Includes: []string{"worlds", "server.properties", "allowlist.json", "permissions.json", "behavior_packs", "resource_packs"}}, nil
	case "execution.plan":
		if err := a.host(); err != nil {
			return nil, err
		}
		path := filepath.Join(c.Directory, executable(a.OS))
		info, err := os.Stat(path)
		if err != nil || info.IsDir() {
			return nil, errors.New("BDS executable missing")
		}
		env := map[string]string{}
		if a.OS == "linux" {
			env["LD_LIBRARY_PATH"] = c.Directory
		}
		return sdk.ExecutionPlan{Executable: path, Directory: c.Directory, Env: env, Endpoints: endpoints(conf), Stop: sdk.StopPlan{Command: "stop", TimeoutSeconds: 30}, ReadyPattern: "Server started"}, nil
	case "provision.import":
		reportProgress(ctx, c, 10, "Validating existing installation")
		if err := a.host(); err != nil {
			return nil, err
		}
		if info, err := os.Stat(filepath.Join(c.Directory, executable(a.OS))); err != nil || info.IsDir() {
			return nil, errors.New("BDS executable missing")
		}
		if _, err := os.Stat(filepath.Join(c.Directory, "server.properties")); err != nil {
			return nil, err
		}
		imported, err := readProperties(c.Directory, c.Version)
		if err != nil {
			return nil, err
		}
		reportProgress(ctx, c, 100, "Import complete")
		return sdk.ProvisionResult{Version: c.Version, Configuration: imported}, nil
	case "provision.install", "provision.update":
		if !accepted(c) {
			return nil, errors.New("Minecraft EULA and privacy consent required before any download")
		}
		if err := a.host(); err != nil {
			return nil, err
		}
		version, err := a.install(ctx, c, m == "provision.update", conf)
		if err != nil {
			return nil, err
		}
		reportProgress(ctx, c, 100, "Installation complete")
		return sdk.ProvisionResult{Version: version, Configuration: conf}, nil
	default:
		return nil, fmt.Errorf("unsupported method %q", m)
	}
}

type versionCatalog struct {
	Release versionChannel `json:"release"`
	Preview versionChannel `json:"preview"`
}

type versionChannel struct {
	Latest   string   `json:"latest"`
	Versions []string `json:"versions"`
}

type versionMetadata struct {
	Version string `json:"version"`
	Binary  struct {
		Linux struct {
			URL    string `json:"url"`
			SHA256 string `json:"sha256"`
		} `json:"linux"`
		Windows struct {
			URL    string `json:"url"`
			SHA256 string `json:"sha256"`
		} `json:"windows"`
	} `json:"binary"`
}

func validVersionID(version string, preview bool) bool {
	if preview {
		return previewVersionPattern.MatchString(version)
	}
	return releaseVersionPattern.MatchString(version)
}

func validateVersionChannel(channel versionChannel, preview bool) error {
	if len(channel.Versions) == 0 || len(channel.Versions) > maxCatalogVersions || !validVersionID(channel.Latest, preview) {
		return errors.New("invalid Bedrock version catalog")
	}
	seen := make(map[string]struct{}, len(channel.Versions))
	latestFound := false
	for _, version := range channel.Versions {
		if len(version) > 64 || !validVersionID(version, preview) {
			return errors.New("invalid Bedrock version catalog")
		}
		if _, exists := seen[version]; exists {
			return errors.New("invalid Bedrock version catalog")
		}
		seen[version] = struct{}{}
		latestFound = latestFound || version == channel.Latest
	}
	if !latestFound {
		return errors.New("invalid Bedrock version catalog")
	}
	return nil
}

func (a *Adapter) catalog(ctx context.Context) (versionCatalog, error) {
	var catalog versionCatalog
	data, err := a.get(ctx, a.MetadataURL, maxCatalogBytes, "raw.githubusercontent.com")
	if err != nil {
		return catalog, err
	}
	if err = json.Unmarshal(data, &catalog); err != nil {
		return catalog, err
	}
	if err = validateVersionChannel(catalog.Release, false); err != nil {
		return catalog, err
	}
	if len(catalog.Preview.Versions) > 0 {
		if err = validateVersionChannel(catalog.Preview, true); err != nil {
			return catalog, err
		}
	}
	for _, preview := range catalog.Preview.Versions {
		for _, release := range catalog.Release.Versions {
			if preview == release {
				return catalog, errors.New("invalid Bedrock version catalog")
			}
		}
	}
	return catalog, nil
}

func (a *Adapter) metadataURL(channel, version string) (string, error) {
	base, err := url.Parse(a.MetadataURL)
	if err != nil || base.Scheme == "" || base.Host == "" || base.User != nil || base.RawQuery != "" || base.Fragment != "" || !strings.HasSuffix(base.Path, "/versions.json") {
		return "", errors.New("invalid Bedrock catalog URL")
	}
	base.Path = strings.TrimSuffix(base.Path, "/versions.json")
	base.Path += "/" + channel + "/" + version + "/metadata.json"
	base.RawPath = ""
	return base.String(), nil
}

func officialArtifactURL(raw string, osName string, preview bool) error {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" && u.Port() != "443" || u.RawQuery != "" || u.Fragment != "" || u.RawPath != "" || path.Clean(u.Path) != u.Path {
		return errors.New("invalid official game artifact URL")
	}
	if u.Hostname() != "www.minecraft.net" && u.Hostname() != "minecraft.net" {
		return errors.New("unexpected game artifact provider")
	}
	name := path.Base(u.Path)
	if path.Dir(path.Dir(u.Path)) != "/bedrockdedicatedserver" || !strings.HasPrefix(name, "bedrock-server-") || !strings.HasSuffix(name, ".zip") || strings.ContainsAny(name, "\\\x00") || len(name) > 128 {
		return errors.New("invalid official game artifact URL")
	}
	wantDirectory := "bin-linux"
	if osName == "windows" {
		wantDirectory = "bin-win"
	}
	if preview {
		wantDirectory += "-preview"
	}
	dir := path.Base(path.Dir(u.Path))
	if dir != wantDirectory {
		return errors.New("invalid official game artifact URL")
	}
	return nil
}

func artifactHosts() []string {
	return []string{"www.minecraft.net", "minecraft.net", "minecraft.azureedge.net"}
}

func (a *Adapter) get(ctx context.Context, rawURL string, maxBytes int64, allowedHosts ...string) ([]byte, error) {
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.User != nil {
		return nil, errors.New("invalid provider URL")
	}
	if !a.allowedURL(parsed, allowedHosts) {
		return nil, errors.New("unexpected provider URL")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 NaviServer-Bedrock/"+PluginVersion)
	client := a.Client
	if client == nil {
		client = http.DefaultClient
	}
	clientCopy := *client
	clientCopy.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if !a.allowedURL(req.URL, allowedHosts) {
			return errors.New("unexpected provider redirect")
		}
		if len(via) >= 10 {
			return errors.New("too many provider redirects")
		}
		return nil
	}
	res, err := clientCopy.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("provider HTTP %d", res.StatusCode)
	}
	if res.ContentLength > maxBytes {
		return nil, errors.New("provider response exceeds size limit")
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, errors.New("provider response exceeds size limit")
	}
	return data, nil
}

func (a *Adapter) allowedURL(u *url.URL, allowedHosts []string) bool {
	if a.AllowTestHTTP && isLoopbackHTTP(u.String()) {
		return u.User == nil
	}
	if u.Scheme != "https" || u.User != nil || u.Port() != "" && u.Port() != "443" {
		return false
	}
	for _, host := range allowedHosts {
		if u.Hostname() == host {
			return true
		}
	}
	return false
}

func isLoopbackHTTP(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "http" && (u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost" || u.Hostname() == "::1")
}

func (a *Adapter) artifact(ctx context.Context, requested string, includeSnapshots bool) (string, string, string, error) {
	catalog, err := a.catalog(ctx)
	if err != nil {
		return "", "", "", err
	}
	version := requested
	if version == "" || version == "latest" {
		version = catalog.Release.Latest
	}
	channel, preview := "release", false
	if validVersionID(version, true) {
		if !includeSnapshots {
			return "", "", "", errors.New("Bedrock previews require includeSnapshots")
		}
		channel, preview = "preview", true
	} else if !validVersionID(version, false) {
		return "", "", "", errors.New("invalid Bedrock version")
	}
	versions := catalog.Release.Versions
	if preview {
		versions = catalog.Preview.Versions
	}
	found := false
	for _, candidate := range versions {
		if candidate == version {
			found = true
			break
		}
	}
	if !found {
		return "", "", "", errors.New("requested Bedrock version is unavailable")
	}
	metaURL, err := a.metadataURL(channel, version)
	if err != nil {
		return "", "", "", err
	}
	data, err := a.get(ctx, metaURL, maxMetadataBytes, "raw.githubusercontent.com")
	if err != nil {
		return "", "", "", err
	}
	var metadata versionMetadata
	if err = json.Unmarshal(data, &metadata); err != nil {
		return "", "", "", err
	}
	if metadata.Version != version {
		return "", "", "", errors.New("Bedrock metadata version mismatch")
	}
	var artifactURL, checksum string
	if a.OS == "windows" {
		artifactURL, checksum = metadata.Binary.Windows.URL, metadata.Binary.Windows.SHA256
	} else if a.OS == "linux" {
		artifactURL, checksum = metadata.Binary.Linux.URL, metadata.Binary.Linux.SHA256
	} else {
		return "", "", "", errors.New("unsupported Bedrock artifact operating system")
	}
	if !(a.AllowTestHTTP && isLoopbackHTTP(artifactURL)) {
		if err = officialArtifactURL(artifactURL, a.OS, preview); err != nil {
			return "", "", "", err
		}
	}
	checksum = strings.ToLower(checksum)
	if len(checksum) != sha256.Size*2 {
		return "", "", "", errors.New("invalid Bedrock artifact SHA-256")
	}
	if _, err = hex.DecodeString(checksum); err != nil {
		return "", "", "", errors.New("invalid Bedrock artifact SHA-256")
	}
	return version, artifactURL, checksum, nil
}

func (a *Adapter) install(ctx context.Context, c sdk.ServerContext, update bool, conf map[string]any) (string, error) {
	progress := func(percent float64, message string) {
		if update {
			percent = 25 + percent*0.6
		}
		reportProgress(ctx, c, percent, message)
	}
	progress(5, "Loading Bedrock version catalog")
	includeSnapshots, _ := conf["includeSnapshots"].(bool)
	version, artifact, checksum, err := a.artifact(ctx, c.Version, includeSnapshots)
	if err != nil {
		return "", err
	}
	progress(15, "Selecting compatible game artifact")
	archive, err := a.get(ctx, artifact, maxArtifactBytes, artifactHosts()...)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(archive)
	if subtle.ConstantTimeCompare([]byte(hex.EncodeToString(digest[:])), []byte(checksum)) != 1 {
		return "", errors.New("Bedrock artifact SHA-256 mismatch")
	}
	progress(40, "Downloading game artifact")
	zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return "", err
	}
	parent := filepath.Dir(c.Directory)
	if err = os.MkdirAll(parent, 0700); err != nil {
		return "", err
	}
	stage, err := os.MkdirTemp(parent, ".bds-stage-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(stage)
	var expanded int64
	step := max(1, len(zr.File)/20)
	for i, f := range zr.File {
		if err = ctx.Err(); err != nil {
			return "", err
		}
		name := filepath.FromSlash(f.Name)
		clean := filepath.Clean(name)
		if filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) || strings.Contains(name, "\\") || f.Mode()&os.ModeSymlink != 0 {
			return "", errors.New("unsafe game archive entry")
		}
		expanded += int64(f.UncompressedSize64)
		if expanded > 2<<30 {
			return "", errors.New("game archive exceeds expanded size limit")
		}
		target := filepath.Join(stage, clean)
		if f.FileInfo().IsDir() {
			if err = os.MkdirAll(target, 0700); err != nil {
				return "", err
			}
			continue
		}
		if err = os.MkdirAll(filepath.Dir(target), 0700); err != nil {
			return "", err
		}
		rc, e := f.Open()
		if e != nil {
			return "", e
		}
		out, e := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			rc.Close()
			return "", e
		}
		_, e = io.Copy(out, rc)
		rc.Close()
		out.Close()
		if e != nil {
			return "", e
		}
		if i%step == 0 || i == len(zr.File)-1 {
			progress(40+35*float64(i+1)/float64(len(zr.File)), "Extracting game files")
		}
	}
	binary := filepath.Join(stage, executable(a.OS))
	if info, e := os.Stat(binary); e != nil || info.IsDir() {
		return "", errors.New("game archive missing executable")
	}
	if a.OS == "linux" {
		if err = os.Chmod(binary, 0700); err != nil {
			return "", err
		}
	}
	if !update {
		entries, e := os.ReadDir(c.Directory)
		if e == nil && len(entries) > 0 {
			return "", errors.New("install directory must be empty; use import for existing data")
		}
		if e != nil && !os.IsNotExist(e) {
			return "", e
		}
		if err = writeProperties(stage, conf); err != nil {
			return "", err
		}
		progress(95, "Publishing installation")
		if err = os.Remove(c.Directory); err != nil && !os.IsNotExist(err) {
			return "", err
		}
		if err = os.Rename(stage, c.Directory); err != nil {
			return "", err
		}
		progress(100, "Installation complete")
		return version, nil
	}
	// Prepare a complete replacement before switching; preserve all existing data.
	merged, err := os.MkdirTemp(parent, ".bds-merged-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(merged)
	if err = copyTree(ctx, c.Directory, merged, false); err != nil {
		return "", err
	}
	if err = copyTree(ctx, stage, merged, true); err != nil {
		return "", err
	}
	progress(80, "Preparing replacement")
	rollback := merged + "-previous"
	if err = os.Rename(c.Directory, rollback); err != nil {
		return "", err
	}
	if err = os.Rename(merged, c.Directory); err != nil {
		if restore := os.Rename(rollback, c.Directory); restore != nil {
			return "", fmt.Errorf("replacement failed: %v; rollback failed: %w", err, restore)
		}
		return "", err
	}
	progress(95, "Applying version update")
	if err = os.RemoveAll(rollback); err != nil {
		return "", fmt.Errorf("updated but previous directory cleanup failed: %w", err)
	}
	progress(100, "Update complete")
	return version, nil
}
func writeProperties(dir string, conf map[string]any) error {
	var b strings.Builder
	for k, v := range conf {
		fmt.Fprintf(&b, "%s=%v\n", k, v)
	}
	return os.WriteFile(filepath.Join(dir, "server.properties"), []byte(b.String()), 0600)
}

func copyTree(ctx context.Context, src, dst string, runtimeOnly bool) error {
	return filepath.WalkDir(src, func(path string, d os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if e = ctx.Err(); e != nil {
			return e
		}
		rel, e := filepath.Rel(src, path)
		if e != nil || rel == "." {
			return e
		}
		first := strings.Split(filepath.ToSlash(rel), "/")[0]
		if runtimeOnly && (first == "worlds" || first == "behavior_packs" || first == "resource_packs" || first == "server.properties" || first == "allowlist.json" || first == "permissions.json") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return errors.New("symlink in BDS installation is not supported")
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0700)
		}
		if e = os.MkdirAll(filepath.Dir(target), 0700); e != nil {
			return e
		}
		in, e := os.Open(path)
		if e != nil {
			return e
		}
		defer in.Close()
		info, e := d.Info()
		if e != nil {
			return e
		}
		out, e := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, info.Mode().Perm())
		if e != nil {
			return e
		}
		_, e = io.Copy(out, in)
		closeErr := out.Close()
		if e != nil {
			return e
		}
		return closeErr
	})
}

func readProperties(dir, version string) (map[string]any, error) {
	b, err := os.ReadFile(filepath.Join(dir, "server.properties"))
	if err != nil {
		return nil, err
	}
	values := map[string]any{}
	schema := Manifest().Types[0].Configuration.Properties
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "#") {
			continue
		}
		kv := strings.SplitN(line, "=", 2)
		if len(kv) != 2 {
			continue
		}
		key := strings.TrimSpace(kv[0])
		spec, ok := schema[key]
		if !ok {
			continue
		}
		v := strings.TrimSpace(kv[1])
		switch spec.Type {
		case "integer":
			n, e := strconv.Atoi(v)
			if e != nil {
				return nil, fmt.Errorf("invalid imported %s", key)
			}
			values[key] = n
		case "boolean":
			n, e := strconv.ParseBool(v)
			if e != nil {
				return nil, fmt.Errorf("invalid imported %s", key)
			}
			values[key] = n
		default:
			if key == "server-udp-ports" {
				if old, ok := values[key].(string); ok && old != "" {
					v = old + "," + v
				}
			}
			values[key] = v
		}
	}
	if _, ok := values["transport"]; !ok {
		values["transport"] = "raknet"
		doc, _ := os.ReadFile(filepath.Join(dir, "bedrock_server_how_to.html"))
		if currentNetherNet(version) || strings.Contains(string(doc), "<b>nethernet</b> (default)") {
			values["transport"] = "nethernet"
		}
	}
	if values["transport"] == "nethernet" {
		if _, ok := values["server-udp-ports"]; !ok {
			values["server-udp-ports"] = ""
		}
		if strings.TrimSpace(values["server-udp-ports"].(string)) == "" { // Import does not mutate ephemeral allocations; require configuration before launch.
			values["server-udp-ports"] = "19133-19142"
			conf, err := configuration(sdk.ServerContext{Configuration: values})
			if err != nil {
				return nil, err
			}
			conf["server-udp-ports"] = ""
			return conf, nil
		}
	}
	return configuration(sdk.ServerContext{Configuration: values})
}
func applyProperties(dir string, conf map[string]any) error {
	path := filepath.Join(dir, "server.properties")
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	lines := strings.Split(string(b), "\n")
	seen := map[string]bool{}
	for i, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		kv := strings.SplitN(line, "=", 2)
		if len(kv) != 2 {
			continue
		}
		key := strings.TrimSpace(kv[0])
		if v, ok := conf[key]; ok {
			if seen[key] {
				lines[i] = "# NaviServer consolidated duplicate " + key
				continue
			}
			lines[i] = fmt.Sprintf("%s=%v", key, v)
			seen[key] = true
		}
	}
	for key, v := range conf {
		if !seen[key] {
			lines = append(lines, fmt.Sprintf("%s=%v", key, v))
		}
	}
	tmp, err := os.CreateTemp(dir, ".properties-")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err = tmp.WriteString(strings.Join(lines, "\n")); err != nil {
		tmp.Close()
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}

func entryPoint() string {
	if runtime.GOOS == "windows" {
		return "minecraft-bedrock.exe"
	}
	return "minecraft-bedrock"
}

func currentNetherNet(version string) bool {
	v := strings.TrimPrefix(version, "1.")
	parts := strings.Split(v, ".")
	if len(parts) < 2 {
		return false
	}
	a, e := strconv.Atoi(parts[0])
	if e != nil {
		return false
	}
	b, e := strconv.Atoi(parts[1])
	return e == nil && (a > 26 || (a == 26 && b >= 50))
}

// udpRanges validates the provider port grammar and returns locally allocated intervals.
func udpRanges(value string) ([][2]int, error) {
	if strings.TrimSpace(value) == "" {
		return nil, errors.New("server-udp-ports requires pinned local ports for NetherNet; configure before launch")
	}
	var out [][2]int
	parse := func(v string) ([2]int, error) {
		bits := strings.Split(v, "-")
		if len(bits) > 2 {
			return [2]int{}, errors.New("invalid UDP range")
		}
		start, e := strconv.Atoi(bits[0])
		if e != nil || start < 1 || start > 65535 {
			return [2]int{}, errors.New("UDP port out of range")
		}
		end := start
		if len(bits) == 2 {
			end, e = strconv.Atoi(bits[1])
			if e != nil || end < start || end > 65535 {
				return [2]int{}, errors.New("invalid UDP range")
			}
		}
		return [2]int{start, end}, nil
	}
	for _, entry := range strings.Split(value, ",") {
		entry = strings.TrimSpace(entry)
		local := entry
		var external string
		if i := strings.LastIndex(entry, ":"); i >= 0 {
			local = entry[i+1:]
			prefix := entry[:i]
			if j := strings.LastIndex(prefix, ":"); j >= 0 {
				ip := strings.Trim(prefix[:j], "[]")
				if net.ParseIP(ip) == nil {
					return nil, errors.New("invalid UDP mapping IP")
				}
				external = prefix[j+1:]
			} else {
				external = prefix
			}
		}
		r, err := parse(local)
		if err != nil {
			return nil, err
		}
		if external != "" {
			ext, err := parse(external)
			if err != nil {
				return nil, err
			}
			if ext[1]-ext[0] != r[1]-r[0] {
				return nil, errors.New("UDP NAT ranges must have equal lengths")
			}
		}
		for _, old := range out {
			if r[0] <= old[1] && old[0] <= r[1] {
				return nil, errors.New("overlapping local UDP ranges")
			}
		}
		out = append(out, r)
	}
	return out, nil
}

func prepareRestore(r sdk.RestoreContext) (sdk.ProvisionResult, error) {
	if r.Status != "STOPPED" {
		return sdk.ProvisionResult{}, errors.New("server must be stopped to prepare restore")
	}
	archived, err := readProperties(r.Directory, r.Version)
	if err != nil {
		return sdk.ProvisionResult{}, err
	}
	target := r.TargetConfiguration
	if target == nil {
		target = r.Configuration
	}
	targetContext := r.ServerContext
	targetContext.Configuration = target
	network, err := configuration(targetContext)
	if err != nil {
		return sdk.ProvisionResult{}, err
	}
	for _, key := range []string{"server-port", "server-portv6", "transport", "server-udp-ports", "server-ip", "enable-lan-visibility"} {
		archived[key] = network[key]
	}
	if _, err = configuration(sdk.ServerContext{Configuration: archived}); err != nil {
		return sdk.ProvisionResult{}, err
	}
	if err = applyProperties(r.Directory, archived); err != nil {
		return sdk.ProvisionResult{}, err
	}
	return sdk.ProvisionResult{Version: r.Version, Configuration: archived}, nil
}
