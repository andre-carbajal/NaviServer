package recipes

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	sdk "github.com/andre-carbajal/NaviServer/plugin-sdk"
)

const (
	SchemaVersion         = 1
	ProviderSchemaVersion = 2
	ProviderID            = "game-recipes"
	MaxDocument           = 256 << 10
)

var (
	identifier   = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
	semanticVer  = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)
	digestFormat = regexp.MustCompile(`^[a-f0-9]{64}$`)
	variableRef  = regexp.MustCompile(`\{\{var:([A-Za-z_][A-Za-z0-9_]*)\}\}`)
	envName      = regexp.MustCompile(`^[A-Z_][A-Z0-9_]*$`)
)

// Document is the strict, versioned recipe wire format. It contains data only:
// executable artifacts are pinned by digest and launched by the core executor.
type Document struct {
	SchemaVersion int                      `json:"schemaVersion"`
	ID            string                   `json:"id"`
	Name          string                   `json:"name"`
	Version       string                   `json:"version"`
	Platforms     []sdk.Platform           `json:"platforms"`
	Capabilities  sdk.Capabilities         `json:"capabilities"`
	Configuration sdk.Schema               `json:"configuration"`
	Terms         []sdk.ConsentRequirement `json:"terms"`
	Provider      *ProviderBinding         `json:"provider,omitempty"`
	Artifact      Artifact                 `json:"artifact"`
	Files         []FileOutput             `json:"files,omitempty"`
	Execution     Execution                `json:"execution"`
}

type ProviderBinding struct {
	PluginID     string `json:"pluginId"`
	VersionRange string `json:"versionRange"`
}

type Artifact struct {
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
	Format string `json:"format"`
}

type FileOutput struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

type Execution struct {
	Executable string            `json:"executable"`
	Args       []string          `json:"args,omitempty"`
	Env        map[string]string `json:"env,omitempty"`
	Endpoints  []Endpoint        `json:"endpoints"`
	Readiness  Readiness         `json:"readiness"`
	Stop       Stop              `json:"stop"`
}

type Endpoint struct {
	Name         string `json:"name"`
	Protocol     string `json:"protocol"`
	Port         int    `json:"port,omitempty"`
	PortVariable string `json:"portVariable,omitempty"`
}

type Readiness struct {
	StdoutPattern  string `json:"stdoutPattern"`
	TimeoutSeconds int    `json:"timeoutSeconds"`
}

type Stop struct {
	Command        string `json:"command"`
	TimeoutSeconds int    `json:"timeoutSeconds"`
}

type Revision struct {
	Document Document `json:"document"`
	Digest   string   `json:"digest"`
}

type Ref struct {
	ID      string `json:"id"`
	Version string `json:"version"`
	Digest  string `json:"digest"`
}

func (d Document) TypeID() string { return "recipe." + d.ID }
func (d Document) SupportsHost(osName, arch, distribution string) bool {
	for _, platform := range d.Platforms {
		if platform.OS == osName && platform.Arch == arch && (platform.Distribution == "" || platform.Distribution == distribution) {
			return true
		}
	}
	return false
}

func HostPlatform() sdk.Platform {
	platform := sdk.Platform{OS: runtime.GOOS, Arch: runtime.GOARCH}
	if runtime.GOOS != "linux" {
		return platform
	}
	if raw, err := os.ReadFile("/etc/os-release"); err == nil {
		platform.Distribution = distributionID(raw)
	}
	return platform
}

func distributionID(raw []byte) string {
	for line := range strings.SplitSeq(string(raw), "\n") {
		if value, ok := strings.CutPrefix(line, "ID="); ok {
			return strings.Trim(value, "\"'")
		}
	}
	return ""
}
func (r Revision) Ref() Ref {
	return Ref{ID: r.Document.ID, Version: r.Document.Version, Digest: r.Digest}
}
func (r Revision) ServerType() sdk.ServerType {
	return sdk.ServerType{ID: r.Document.TypeID(), Name: r.Document.Name, Capabilities: r.Document.Capabilities, Configuration: r.Document.Configuration, PortAllocations: r.PortAllocations()}
}

// PortAllocations maps the immutable recipe endpoint contract onto the schema
// values the core may allocate. Literal recipe endpoints remain fixed.
func (r Revision) PortAllocations() []sdk.PortAllocation {
	allocations := make([]sdk.PortAllocation, 0, len(r.Document.Execution.Endpoints))
	for i, endpoint := range r.Document.Execution.Endpoints {
		allocation := sdk.PortAllocation{Name: endpoint.Name, Protocol: endpoint.Protocol, Primary: i == 0}
		if endpoint.PortVariable != "" {
			allocation.ConfigKey = endpoint.PortVariable
		} else {
			allocation.Port = endpoint.Port
		}
		allocations = append(allocations, allocation)
	}
	return allocations
}

func Parse(raw []byte) (Revision, error) {
	if len(raw) == 0 || len(raw) > MaxDocument || !utf8.Valid(raw) {
		return Revision{}, errors.New("recipe document is empty, too large, or invalid UTF-8")
	}
	if err := rejectDuplicateKeys(raw); err != nil {
		return Revision{}, err
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var document Document
	if err := decoder.Decode(&document); err != nil {
		return Revision{}, fmt.Errorf("invalid recipe JSON: %w", err)
	}
	if err := ensureEOF(decoder); err != nil {
		return Revision{}, err
	}
	if err := Validate(document); err != nil {
		return Revision{}, err
	}
	canonical, err := json.Marshal(document)
	if err != nil {
		return Revision{}, err
	}
	digest := sha256.Sum256(canonical)
	return Revision{Document: document, Digest: hex.EncodeToString(digest[:])}, nil
}

func Validate(d Document) error {
	if (d.SchemaVersion != SchemaVersion && d.SchemaVersion != ProviderSchemaVersion) || !identifier.MatchString(d.ID) || strings.TrimSpace(d.Name) == "" || !semanticVer.MatchString(d.Version) {
		return errors.New("unsupported recipe identity or schema version")
	}
	if len(d.Platforms) == 0 {
		return errors.New("recipe must declare at least one platform")
	}
	platforms := make(map[string]bool, len(d.Platforms))
	for _, platform := range d.Platforms {
		if platform.OS == "" || platform.Arch == "" || platform.MinVersion != "" || (platform.Distribution != "" && (platform.OS != "linux" || !identifier.MatchString(platform.Distribution))) {
			return errors.New("invalid recipe platform")
		}
		key := platform.OS + "/" + platform.Arch + "/" + platform.Distribution
		if platforms[key] {
			return errors.New("duplicate recipe platform")
		}
		platforms[key] = true
	}
	if err := sdk.ValidateMetricDescriptors(d.Capabilities.Metrics); err != nil {
		return fmt.Errorf("invalid recipe metric declaration: %w", err)
	}
	providerCapabilities := d.Capabilities.Players || d.Capabilities.Addons || len(d.Capabilities.Metrics) != 0
	if d.SchemaVersion == SchemaVersion && (d.Provider != nil || providerCapabilities) {
		return errors.New("recipe v1 cannot declare provider bindings or provider-specific capabilities")
	}
	if d.Provider != nil && (d.SchemaVersion != ProviderSchemaVersion || !identifier.MatchString(d.Provider.PluginID) || sdk.ValidateVersionConstraint(d.Provider.VersionRange) != nil) {
		return errors.New("invalid recipe provider binding")
	}
	if providerCapabilities && d.Provider == nil {
		return errors.New("provider-specific capabilities require a declared provider")
	}
	if d.Configuration.Type != "object" {
		return errors.New("recipe configuration must be an object schema")
	}
	if err := sdk.ValidateSchema(d.Configuration); err != nil {
		return fmt.Errorf("invalid recipe configuration schema: %w", err)
	}
	if schemaHasSecrets(d.Configuration) {
		return errors.New("recipe v1 does not support secret configuration fields")
	}
	if err := validateTerms(d.Terms); err != nil {
		return err
	}
	if err := validateArtifact(d.Artifact); err != nil {
		return err
	}
	variables := d.Configuration.Properties
	outputPaths := make(map[string]bool, len(d.Files))
	for _, file := range d.Files {
		if !safeRelativePath(file.Path) || len(file.Content) > MaxDocument || outputPaths[file.Path] {
			return errors.New("invalid recipe output path or content size")
		}
		outputPaths[file.Path] = true
		if err := validateTemplate(file.Content, variables, true); err != nil {
			return fmt.Errorf("invalid recipe output template: %w", err)
		}
	}
	return validateExecution(d.Execution, variables)
}

func validateTerms(terms []sdk.ConsentRequirement) error {
	if len(terms) == 0 || len(terms) > 16 {
		return errors.New("recipe must declare between 1 and 16 terms")
	}
	seen := make(map[string]bool, len(terms))
	for _, term := range terms {
		u, err := url.Parse(term.URL)
		if !identifier.MatchString(term.ID) || seen[term.ID] || strings.TrimSpace(term.Title) == "" || len(term.Title) > 160 || strings.TrimSpace(term.Version) == "" || len(term.Version) > 64 || err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || net.ParseIP(u.Hostname()) != nil || len(term.URL) > 2048 {
			return errors.New("recipe contains invalid or unsafe terms metadata")
		}
		seen[term.ID] = true
	}
	return nil
}

func ValidateConsent(terms []sdk.ConsentRequirement, receipts []sdk.ConsentReceipt, actorID string) error {
	if actorID == "" || len(receipts) != len(terms) {
		return errors.New("all recipe terms must be explicitly accepted")
	}
	accepted := make(map[string]string, len(receipts))
	for _, receipt := range receipts {
		if receipt.ID == "" || accepted[receipt.ID] != "" || receipt.UserID != actorID {
			return errors.New("invalid recipe terms receipt")
		}
		if _, err := time.Parse(time.RFC3339, receipt.AcceptedAt); err != nil {
			return errors.New("invalid recipe terms receipt")
		}
		accepted[receipt.ID] = receipt.Version
	}
	for _, term := range terms {
		if accepted[term.ID] != term.Version {
			return errors.New("all recipe terms must be explicitly accepted")
		}
	}
	return nil
}

func validateArtifact(a Artifact) error {
	u, err := url.Parse(a.URL)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.RawFragment != "" || strings.Contains(a.URL, "#") || net.ParseIP(u.Hostname()) != nil || (u.Port() != "" && u.Port() != "443") {
		return errors.New("artifact must use HTTPS on port 443 with a hostname and no credentials, query, or fragment")
	}
	if len(a.URL) > 2048 || !digestFormat.MatchString(a.SHA256) || (a.Format != "zip" && a.Format != "tar.gz") {
		return errors.New("artifact requires a SHA-256 digest and supported archive format")
	}
	return nil
}

func validateExecution(e Execution, variables map[string]sdk.Schema) error {
	if !safeRelativePath(e.Executable) {
		return errors.New("execution executable must be a relative path")
	}
	for _, arg := range e.Args {
		if strings.ContainsRune(arg, '\x00') {
			return errors.New("execution argument contains a NUL byte")
		}
		if err := validateTemplate(arg, variables, false); err != nil {
			return fmt.Errorf("invalid execution argument template: %w", err)
		}
	}
	for key, value := range e.Env {
		// Linux game archives may ship shared libraries beside the executable; only the validated instance directory is safe to search.
		if !envName.MatchString(key) || key == "PATH" || key == "HOME" || key == "LD_PRELOAD" || (key == "LD_LIBRARY_PATH" && value != ".") || strings.ContainsRune(value, '\x00') {
			return errors.New("invalid or reserved execution environment variable")
		}
		if err := validateTemplate(value, variables, false); err != nil {
			return fmt.Errorf("invalid execution environment template: %w", err)
		}
	}
	if len(e.Endpoints) == 0 {
		return errors.New("execution must declare at least one endpoint")
	}
	seen := make(map[string]bool, len(e.Endpoints))
	for _, endpoint := range e.Endpoints {
		if !identifier.MatchString(endpoint.Name) || seen[endpoint.Name] || (endpoint.Protocol != "tcp" && endpoint.Protocol != "udp") {
			return errors.New("invalid or duplicate recipe endpoint")
		}
		seen[endpoint.Name] = true
		if endpoint.PortVariable == "" {
			if endpoint.Port < 1 || endpoint.Port > 65535 {
				return errors.New("recipe endpoint port must be 1..65535")
			}
			continue
		}
		if endpoint.Port != 0 {
			return errors.New("endpoint must use a fixed port or a port variable, not both")
		}
		variable, ok := variables[endpoint.PortVariable]
		if !ok || variable.Type != "integer" || variable.Minimum == nil || variable.Maximum == nil || *variable.Minimum < 1 || *variable.Maximum > 65535 {
			return errors.New("endpoint port variable must be a bounded integer from 1 to 65535")
		}
	}
	if len(e.Readiness.StdoutPattern) == 0 || len(e.Readiness.StdoutPattern) > 256 || e.Readiness.TimeoutSeconds < 1 || e.Readiness.TimeoutSeconds > 600 {
		return errors.New("readiness requires a bounded pattern and timeout from 1 to 600 seconds")
	}
	if _, err := regexp.Compile(e.Readiness.StdoutPattern); err != nil {
		return errors.New("invalid readiness expression")
	}
	if strings.TrimSpace(e.Stop.Command) == "" || strings.ContainsAny(e.Stop.Command, "\r\n\x00") || e.Stop.TimeoutSeconds < 1 || e.Stop.TimeoutSeconds > 300 {
		return errors.New("stop policy requires a single-line command and timeout from 1 to 300 seconds")
	}
	return nil
}

func validateTemplate(value string, variables map[string]sdk.Schema, fileContent bool) error {
	if strings.ContainsRune(value, '\x00') {
		return errors.New("template contains a NUL byte")
	}
	for _, match := range variableRef.FindAllStringSubmatch(value, -1) {
		schema, ok := variables[match[1]]
		if !ok {
			return fmt.Errorf("unknown variable %q", match[1])
		}
		if fileContent && schema.Type != "integer" && schema.Type != "number" && schema.Type != "boolean" {
			return fmt.Errorf("file templates only interpolate numeric or boolean variables")
		}
	}
	stripped := variableRef.ReplaceAllString(value, "")
	if strings.Contains(stripped, "{{") || strings.Contains(stripped, "}}") {
		return errors.New("malformed variable reference")
	}
	return nil
}

func schemaHasSecrets(schema sdk.Schema) bool {
	if schema.Secret || (schema.Items != nil && schemaHasSecrets(*schema.Items)) {
		return true
	}
	for _, child := range schema.Properties {
		if schemaHasSecrets(child) {
			return true
		}
	}
	return false
}

func safeRelativePath(value string) bool {
	if value == "" || strings.ContainsAny(value, "\\:\x00") || path.IsAbs(value) || path.Clean(value) != value {
		return false
	}
	for part := range strings.SplitSeq(value, "/") {
		if part == "" || part == "." || part == ".." || windowsUnsafePathPart(part) {
			return false
		}
	}
	return true
}

func windowsUnsafePathPart(part string) bool {
	if strings.TrimRight(part, ". ") != part || strings.ContainsAny(part, "<>\"|?*") {
		return true
	}
	for _, char := range part {
		if char < 0x20 {
			return true
		}
	}
	device := strings.ToUpper(strings.SplitN(part, ".", 2)[0])
	if device == "CON" || device == "PRN" || device == "AUX" || device == "NUL" || device == "CONIN$" || device == "CONOUT$" {
		return true
	}
	return len(device) == 4 && (strings.HasPrefix(device, "COM") || strings.HasPrefix(device, "LPT")) && device[3] >= '1' && device[3] <= '9'
}

func rejectDuplicateKeys(raw []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := consumeJSONValue(decoder); err != nil {
		return fmt.Errorf("invalid recipe JSON: %w", err)
	}
	if err := ensureEOF(decoder); err != nil {
		return err
	}
	return nil
}

func consumeJSONValue(decoder *json.Decoder) error {
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	delim, ok := token.(json.Delim)
	if !ok {
		return nil
	}
	switch delim {
	case '{':
		seen := map[string]bool{}
		for decoder.More() {
			keyToken, err := decoder.Token()
			if err != nil {
				return err
			}
			key, ok := keyToken.(string)
			if !ok || seen[key] {
				return errors.New("recipe JSON contains a duplicate object key")
			}
			seen[key] = true
			if err := consumeJSONValue(decoder); err != nil {
				return err
			}
		}
		_, err = decoder.Token()
		return err
	case '[':
		for decoder.More() {
			if err := consumeJSONValue(decoder); err != nil {
				return err
			}
		}
		_, err = decoder.Token()
		return err
	default:
		return errors.New("invalid recipe JSON delimiter")
	}
}

func ensureEOF(decoder *json.Decoder) error {
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return errors.New("recipe JSON must contain exactly one value")
	}
	return nil
}

// Store persists validated revisions as immutable, mode-restricted JSON files.
// The daemon is single-writer; the mutex makes imports deterministic in-process.
type Store struct {
	root string
	mu   sync.Mutex
}

func NewStore(root string) (*Store, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		return nil, err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	return &Store{root: root}, nil
}

func (s *Store) Import(raw []byte) (Revision, error) {
	revision, err := Parse(raw)
	if err != nil {
		return Revision{}, err
	}
	canonical, err := json.Marshal(revision.Document)
	if err != nil {
		return Revision{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	directory := filepath.Join(s.root, revision.Document.ID)
	if err := os.MkdirAll(directory, 0700); err != nil {
		return Revision{}, err
	}
	if err := s.verifyDirectory(directory); err != nil {
		return Revision{}, err
	}
	file := filepath.Join(directory, revision.Document.Version+".json")
	if info, statErr := os.Lstat(file); statErr == nil && !info.Mode().IsRegular() {
		return Revision{}, errors.New("recipe revision is not a regular file")
	}
	if existing, err := os.ReadFile(file); err == nil {
		prior, parseErr := Parse(existing)
		if parseErr != nil {
			return Revision{}, fmt.Errorf("stored recipe revision is invalid: %w", parseErr)
		}
		if prior.Digest != revision.Digest {
			return Revision{}, errors.New("recipe revision is immutable; version already exists with different content")
		}
		return prior, nil
	} else if !os.IsNotExist(err) {
		return Revision{}, err
	}
	if err := writeAtomic(file, canonical); err != nil {
		return Revision{}, err
	}
	return revision, nil
}

func (s *Store) Resolve(ref Ref) (Revision, error) {
	if !identifier.MatchString(ref.ID) || !semanticVer.MatchString(ref.Version) || !digestFormat.MatchString(ref.Digest) {
		return Revision{}, errors.New("invalid recipe revision reference")
	}
	file := filepath.Join(s.root, ref.ID, ref.Version+".json")
	if err := s.verifyDirectory(filepath.Dir(file)); err != nil {
		return Revision{}, err
	}
	info, err := os.Lstat(file)
	if err != nil {
		return Revision{}, err
	}
	if !info.Mode().IsRegular() {
		return Revision{}, errors.New("recipe revision is not a regular file")
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return Revision{}, err
	}
	revision, err := Parse(data)
	if err != nil {
		return Revision{}, err
	}
	if revision.Document.ID != ref.ID || revision.Document.Version != ref.Version || revision.Digest != ref.Digest {
		return Revision{}, errors.New("recipe revision reference does not match stored content")
	}
	return revision, nil
}

func (s *Store) List() ([]Revision, error) {
	entries, err := os.ReadDir(s.root)
	if err != nil {
		return nil, err
	}
	var revisions []Revision
	for _, entry := range entries {
		if !entry.IsDir() || !identifier.MatchString(entry.Name()) {
			continue
		}
		directory := filepath.Join(s.root, entry.Name())
		if err := s.verifyDirectory(directory); err != nil {
			return nil, err
		}
		files, err := os.ReadDir(directory)
		if err != nil {
			return nil, err
		}
		for _, file := range files {
			if file.IsDir() || filepath.Ext(file.Name()) != ".json" {
				continue
			}
			filePath := filepath.Join(directory, file.Name())
			info, err := os.Lstat(filePath)
			if err != nil {
				return nil, err
			}
			if !info.Mode().IsRegular() {
				return nil, errors.New("recipe registry entry is not a regular file")
			}
			data, err := os.ReadFile(filePath)
			if err != nil {
				return nil, err
			}
			revision, err := Parse(data)
			if err != nil {
				return nil, err
			}
			if revision.Document.ID != entry.Name() || revision.Document.Version+".json" != file.Name() {
				return nil, errors.New("recipe registry path does not match document identity")
			}
			revisions = append(revisions, revision)
		}
	}
	sort.Slice(revisions, func(i, j int) bool {
		if revisions[i].Document.ID == revisions[j].Document.ID {
			return revisions[i].Document.Version < revisions[j].Document.Version
		}
		return revisions[i].Document.ID < revisions[j].Document.ID
	})
	return revisions, nil
}

func (s *Store) verifyDirectory(directory string) error {
	info, err := os.Lstat(directory)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("recipe registry directory is not a real directory")
	}
	resolved, err := filepath.EvalSymlinks(directory)
	if err != nil {
		return err
	}
	relative, err := filepath.Rel(s.root, resolved)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) || filepath.IsAbs(relative) {
		return errors.New("recipe registry path escapes its root")
	}
	return nil
}

func writeAtomic(path string, content []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".recipe-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if err := tmp.Chmod(0600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(content); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpPath, path)
}
