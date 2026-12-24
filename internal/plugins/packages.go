package plugins

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	sdk "github.com/andre-carbajal/NaviServer/plugin-sdk"
	"io"
	gamerecipes "naviserver/internal/recipes"
	"naviserver/internal/updater"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

type UpdatePolicy struct {
	Automatic     bool `json:"automatic"`
	IntervalHours int  `json:"intervalHours"`
}
type Record struct {
	Manifest        sdk.Manifest         `json:"manifest"`
	Source          string               `json:"source"`
	Version         string               `json:"version"`
	Status          string               `json:"status"`
	UpdatePolicy    UpdatePolicy         `json:"updatePolicy"`
	UI              []sdk.UIContribution `json:"ui,omitempty"`
	Directory       string               `json:"directory,omitempty"`
	DeferredVersion string               `json:"deferredVersion,omitempty"`
	Deferred        string               `json:"deferred,omitempty"`
	// Required is computed at runtime (never persisted) and marks bundled
	// default plugins that the daemon refuses to remove.
	Required bool `json:"required,omitempty"`
}
type TypeRegistration struct {
	PluginID        string               `json:"pluginId"`
	PluginVersion   string               `json:"pluginVersion,omitempty"`
	ProviderID      string               `json:"providerId,omitempty"`
	TypeID          string               `json:"typeId"`
	Name            string               `json:"name"`
	Icon            string               `json:"icon,omitempty"`
	Configuration   sdk.Schema           `json:"configuration"`
	Capabilities    sdk.Capabilities     `json:"capabilities"`
	PortAllocations []sdk.PortAllocation `json:"portAllocations"`
	Recipe          *gamerecipes.Ref     `json:"recipe,omitempty"`
}
type RecipeProvider struct {
	Record  Record
	Binding sdk.TypeBinding
}
type inventory struct {
	Records map[string]Record `json:"records"`
	Removed map[string]bool   `json:"removed"`
}

// ActivationSnapshot keeps data rollback available until the package transaction
// is durably committed. RecoverSnapshot must make both outcomes idempotent.
type ActivationSnapshot struct {
	ID       string
	Activate func() error
	Commit   func() error
	Rollback func() error
	Finalize func() error
}

type ActivationSnapshotRef struct {
	ID          string `json:"id"`
	PluginID    string `json:"pluginId"`
	FromVersion string `json:"fromVersion"`
	ToVersion   string `json:"toVersion"`
}

type Manager struct {
	Snapshot          func(context.Context, string, string, string, string) (*ActivationSnapshot, error)
	RecoverSnapshot   func(context.Context, ActivationSnapshotRef, bool) error
	InventoryStore    InventoryStore
	root              string
	mu                sync.Mutex
	typeMu            sync.Mutex
	state             inventory
	hosts             map[string]*Host
	activationBlocked map[string]bool
	recipeStore       *gamerecipes.Store
	leases            map[string]*sync.Mutex
	required          map[string]bool
	token             string
	ConfigureHost     func(*Host)
	CanRemove         func(string) error
	CanUpdate         func(string) error
	Client            *http.Client
	APIBase           string
}

// SetRecipeStore attaches immutable recipe revisions to the existing type registry.
func (m *Manager) SetRecipeStore(store *gamerecipes.Store) {
	m.typeMu.Lock()
	defer m.typeMu.Unlock()
	m.mu.Lock()
	m.recipeStore = store
	m.mu.Unlock()
}

func (m *Manager) ImportRecipe(raw []byte) (gamerecipes.Revision, error) {
	revision, err := gamerecipes.Parse(raw)
	if err != nil {
		return gamerecipes.Revision{}, err
	}
	m.typeMu.Lock()
	defer m.typeMu.Unlock()
	m.mu.Lock()
	store := m.recipeStore
	for owner, record := range m.state.Records {
		if owner == gamerecipes.ProviderID {
			m.mu.Unlock()
			return gamerecipes.Revision{}, errors.New("recipe provider ID is reserved")
		}
		for _, item := range record.Manifest.Types {
			if item.ID == revision.Document.TypeID() {
				m.mu.Unlock()
				return gamerecipes.Revision{}, fmt.Errorf("recipe type ID %q is already owned by plugin %q", item.ID, owner)
			}
		}
	}
	m.mu.Unlock()
	if store == nil {
		return gamerecipes.Revision{}, errors.New("recipe registry unavailable")
	}
	return store.Import(raw)
}

func (m *Manager) ServerTypes() ([]TypeRegistration, error) {
	m.mu.Lock()
	store := m.recipeStore
	result := make([]TypeRegistration, 0)
	for _, record := range m.state.Records {
		for _, item := range record.Manifest.Types {
			icon := item.Icon
			if icon == "" {
				icon = record.Manifest.Icon
			}
			result = append(result, TypeRegistration{PluginID: record.Manifest.ID, PluginVersion: record.Manifest.Version, TypeID: item.ID, Name: item.Name, Icon: icon, Configuration: item.Configuration, Capabilities: item.Capabilities, PortAllocations: item.PortAllocations})
		}
	}
	m.mu.Unlock()
	if store != nil {
		revisions, err := store.List()
		if err != nil {
			return nil, err
		}
		latest := map[string]gamerecipes.Revision{}
		for _, revision := range revisions {
			prior, ok := latest[revision.Document.ID]
			if !ok || compareRecipeVersions(revision.Document.Version, prior.Document.Version) > 0 {
				latest[revision.Document.ID] = revision
			}
		}
		for _, revision := range latest {
			item := revision.ServerType()
			provider := m.resolveRecipeProvider(revision)
			item.Capabilities = recipeCapabilities(revision.Document.Capabilities, provider)
			registration := TypeRegistration{PluginID: gamerecipes.ProviderID, TypeID: item.ID, Name: item.Name, Configuration: item.Configuration, Capabilities: item.Capabilities, PortAllocations: item.PortAllocations, Recipe: new(revision.Ref())}
			if provider != nil {
				registration.ProviderID = provider.Record.Manifest.ID
			}
			result = append(result, registration)
		}
	}
	seen := map[string]string{}
	for _, item := range result {
		if owner, ok := seen[item.TypeID]; ok && owner != item.PluginID {
			return nil, fmt.Errorf("server type ID %q has multiple owners", item.TypeID)
		}
		seen[item.TypeID] = item.PluginID
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].PluginID == result[j].PluginID {
			return result[i].TypeID < result[j].TypeID
		}
		return result[i].PluginID < result[j].PluginID
	})
	return result, nil
}

func (m *Manager) RecipeRevisions() ([]gamerecipes.Revision, error) {
	m.mu.Lock()
	store := m.recipeStore
	m.mu.Unlock()
	if store == nil {
		return nil, errors.New("recipe registry unavailable")
	}
	return store.List()
}

func (m *Manager) ResolveRecipe(ref gamerecipes.Ref) (gamerecipes.Revision, error) {
	m.mu.Lock()
	store := m.recipeStore
	m.mu.Unlock()
	if store == nil {
		return gamerecipes.Revision{}, errors.New("recipe registry unavailable")
	}
	return store.Resolve(ref)
}

func (m *Manager) ResolveRecipeProvider(ref gamerecipes.Ref) (*RecipeProvider, error) {
	revision, err := m.ResolveRecipe(ref)
	if err != nil {
		return nil, err
	}
	return m.resolveRecipeProvider(revision), nil
}

func (m *Manager) resolveRecipeProvider(revision gamerecipes.Revision) *RecipeProvider {
	binding := revision.Document.Provider
	if binding == nil {
		return nil
	}
	m.mu.Lock()
	record, installed := m.state.Records[binding.PluginID]
	m.mu.Unlock()
	if !installed || !sdk.VersionMatches(record.Manifest.Version, binding.VersionRange) {
		return nil
	}
	for _, candidate := range record.Manifest.ProviderBindings {
		if candidate.TypeID != revision.Document.TypeID() || !sdk.VersionMatches(revision.Document.Version, candidate.RecipeVersionRange) || !providerCapabilitiesWithin(revision.Document.Capabilities, candidate.Capabilities) {
			continue
		}
		return &RecipeProvider{Record: record, Binding: candidate}
	}
	return nil
}

func providerCapabilitiesWithin(allowed, offered sdk.Capabilities) bool {
	if offered.Console || offered.Files || offered.Backups || (offered.Players && !allowed.Players) || (offered.Addons && !allowed.Addons) {
		return false
	}
	declared := make(map[string]sdk.MetricDescriptor, len(allowed.Metrics))
	for _, metric := range allowed.Metrics {
		declared[metric.ID] = metric
	}
	for _, metric := range offered.Metrics {
		if declared[metric.ID] != metric {
			return false
		}
	}
	return true
}

func recipeCapabilities(allowed sdk.Capabilities, provider *RecipeProvider) sdk.Capabilities {
	if provider == nil {
		allowed.Players = false
		allowed.Addons = false
		allowed.Metrics = nil
		return allowed
	}
	offered := provider.Binding.Capabilities
	allowed.Players = allowed.Players && offered.Players
	allowed.Addons = allowed.Addons && offered.Addons
	metrics := make([]sdk.MetricDescriptor, 0, len(allowed.Metrics))
	for _, metric := range allowed.Metrics {
		if slices.Contains(offered.Metrics, metric) {
			metrics = append(metrics, metric)
		}
	}
	allowed.Metrics = metrics
	return allowed
}

func (m *Manager) validateManifestTypeIDs(manifest sdk.Manifest) error {
	if manifest.ID == gamerecipes.ProviderID {
		return errors.New("plugin ID game-recipes is reserved for the built-in recipe engine")
	}
	m.mu.Lock()
	store := m.recipeStore
	for owner, record := range m.state.Records {
		if owner == manifest.ID {
			continue
		}
		for _, current := range record.Manifest.Types {
			for _, candidate := range manifest.Types {
				if current.ID == candidate.ID {
					m.mu.Unlock()
					return fmt.Errorf("server type ID %q is already owned by plugin %q", candidate.ID, owner)
				}
			}
		}
	}
	m.mu.Unlock()
	if store == nil {
		return nil
	}
	revisions, err := store.List()
	if err != nil {
		return err
	}
	for _, revision := range revisions {
		for _, candidate := range manifest.Types {
			if candidate.ID == revision.Document.TypeID() {
				return fmt.Errorf("server type ID %q is already owned by the recipe registry", candidate.ID)
			}
		}
	}
	return nil
}

func (m *Manager) ResolveType(pluginID, typeID string, ref *gamerecipes.Ref) (sdk.ServerType, error) {
	if pluginID == gamerecipes.ProviderID {
		if ref == nil || ref.ID == "" {
			return sdk.ServerType{}, errors.New("recipe revision pin required")
		}
		m.mu.Lock()
		store := m.recipeStore
		m.mu.Unlock()
		if store == nil {
			return sdk.ServerType{}, errors.New("recipe registry unavailable")
		}
		revision, err := store.Resolve(*ref)
		if err != nil {
			return sdk.ServerType{}, err
		}
		if revision.Document.TypeID() != typeID {
			return sdk.ServerType{}, errors.New("recipe pin does not match server type")
		}
		serverType := revision.ServerType()
		serverType.Capabilities = recipeCapabilities(revision.Document.Capabilities, m.resolveRecipeProvider(revision))
		return serverType, nil
	}
	host, err := m.Get(pluginID)
	if err != nil {
		return sdk.ServerType{}, err
	}
	for _, item := range host.Manifest.Types {
		if item.ID == typeID {
			return item, nil
		}
	}
	return sdk.ServerType{}, errors.New("server type not found")
}

//go:fix inline
func ptrRecipeRef(ref gamerecipes.Ref) *gamerecipes.Ref { return new(ref) }

func compareRecipeVersions(a, b string) int {
	left, right := strings.Split(a, "."), strings.Split(b, ".")
	for i := range 3 {
		if cmp := compareNumericVersion(left[i], right[i]); cmp != 0 {
			return cmp
		}
	}
	return 0
}

func compareNumericVersion(a, b string) int {
	if len(a) < len(b) || len(a) == len(b) && a < b {
		return -1
	}
	if len(a) > len(b) || a > b {
		return 1
	}
	return 0
}

func NewManager(root string) (*Manager, error) {
	if err := os.MkdirAll(root, 0700); err != nil {
		return nil, err
	}
	m := &Manager{root: root, hosts: map[string]*Host{}, activationBlocked: map[string]bool{}, leases: map[string]*sync.Mutex{}, state: inventory{Records: map[string]Record{}, Removed: map[string]bool{}}, APIBase: "https://api.github.com"}
	m.Client = &http.Client{Timeout: 2 * time.Minute, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) > 5 {
			return errors.New("too many redirects")
		}
		if req.URL.Scheme != "https" {
			return errors.New("unsafe download redirect")
		}
		req.Header.Del("Authorization")
		return nil
	}}
	b, err := os.ReadFile(filepath.Join(root, "inventory.json"))
	if err == nil {
		if err = json.Unmarshal(b, &m.state); err != nil {
			return nil, err
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	if m.state.Records == nil {
		m.state.Records = map[string]Record{}
	}
	if m.state.Removed == nil {
		m.state.Removed = map[string]bool{}
	}
	if b, err = os.ReadFile(filepath.Join(root, "github-token")); err == nil {
		m.token = string(b)
	}
	for id, r := range m.state.Records {
		if r.Directory == "" {
			r.Directory = filepath.Join(root, "packages", id, r.Version)
		}
		m.state.Records[id] = r
		m.hosts[id] = NewHost(r.Manifest, r.Directory)
	}
	return m, nil
}
func atomicFile(path string, b []byte) error {
	f, e := os.CreateTemp(filepath.Dir(path), ".transaction-")
	if e != nil {
		return e
	}
	n := f.Name()
	defer os.Remove(n)
	if e = f.Chmod(0600); e == nil {
		_, e = f.Write(b)
	}
	if e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e == nil {
		e = ce
	}
	if e != nil {
		return e
	}
	return os.Rename(n, path)
}
func (m *Manager) save() error {
	b, e := json.MarshalIndent(m.state, "", "  ")
	if e != nil {
		return e
	}
	if m.InventoryStore != nil {
		return m.InventoryStore.SavePluginInventory(b)
	}
	return atomicFile(filepath.Join(m.root, "inventory.json"), b)
}
func (m *Manager) Acquire(id string) func() {
	m.mu.Lock()
	l := m.leases[id]
	if l == nil {
		l = &sync.Mutex{}
		m.leases[id] = l
	}
	m.mu.Unlock()
	l.Lock()
	return l.Unlock
}
func (m *Manager) List() []Record {
	m.mu.Lock()
	defer m.mu.Unlock()
	rs := []Record{}
	for _, r := range m.state.Records {
		r.Required = m.required[r.Manifest.ID]
		rs = append(rs, r)
	}
	sort.Slice(rs, func(i, j int) bool { return rs[i].Manifest.ID < rs[j].Manifest.ID })
	return rs
}
func (m *Manager) Get(id string) (*Host, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.activationBlocked[id] {
		return nil, errors.New("plugin activation recovery is pending daemon restart")
	}
	h := m.hosts[id]
	if h == nil {
		return nil, errors.New("plugin not installed")
	}
	return h, nil
}
func (m *Manager) SetGitHubToken(token string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if strings.ContainsAny(token, "\r\n") {
		return errors.New("invalid token")
	}
	if err := atomicFile(filepath.Join(m.root, "github-token"), []byte(token)); err != nil {
		return err
	}
	m.token = token
	return nil
}
func (m *Manager) HasGitHubToken() bool { m.mu.Lock(); defer m.mu.Unlock(); return m.token != "" }
func (m *Manager) SetPolicy(id string, auto bool, hours int) error {
	if hours < 1 || hours > 8760 {
		return errors.New("intervalHours must be 1..8760")
	}
	done := m.Acquire(id)
	defer done()
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.state.Records[id]
	if !ok {
		return errors.New("plugin not installed")
	}
	old := r
	r.UpdatePolicy = UpdatePolicy{auto, hours}
	m.state.Records[id] = r
	if err := m.save(); err != nil {
		m.state.Records[id] = old
		return err
	}
	return nil
}

// ErrRequiredPlugin is returned when removing a bundled default plugin that
// the daemon has marked as required.
var ErrRequiredPlugin = errors.New("this bundled default plugin is required and cannot be removed")

// MarkRequired protects a bundled default plugin from removal. It also clears
// any removal tombstone left by earlier versions so the next RegisterBuiltin
// call restores the plugin.
func (m *Manager) MarkRequired(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.required == nil {
		m.required = map[string]bool{}
	}
	m.required[id] = true
	if m.state.Removed[id] {
		delete(m.state.Removed, id)
		if err := m.save(); err != nil {
			m.state.Removed[id] = true
			return err
		}
	}
	return nil
}

// IsRequired reports whether id is a protected bundled default plugin.
func (m *Manager) IsRequired(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.required[id]
}

func (m *Manager) Remove(id string) error {
	done := m.Acquire(id)
	defer done()
	if m.IsRequired(id) {
		return ErrRequiredPlugin
	}
	if m.CanRemove != nil {
		if e := m.CanRemove(id); e != nil {
			return e
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.state.Records[id]
	if !ok {
		return errors.New("plugin not installed")
	}
	delete(m.state.Records, id)
	m.state.Removed[id] = true
	if e := m.save(); e != nil {
		m.state.Records[id] = r
		delete(m.state.Removed, id)
		return e
	}
	if h := m.hosts[id]; h != nil {
		h.Close()
	}
	delete(m.hosts, id)
	return nil
}
func (m *Manager) RegisterBuiltin(manifest sdk.Manifest, dir string) error {
	done := m.Acquire(manifest.ID)
	defer done()
	m.typeMu.Lock()
	defer m.typeMu.Unlock()
	if err := m.validateManifestTypeIDs(manifest); err != nil {
		return err
	}
	if err := validateManifestIcons(manifest, dir); err != nil {
		return err
	}
	m.mu.Lock()
	if m.state.Removed[manifest.ID] {
		m.mu.Unlock()
		return nil
	}
	previous, exists := m.state.Records[manifest.ID]
	oldHost := m.hosts[manifest.ID]
	if exists {
		oldDir, _ := filepath.Abs(previous.Directory)
		newDir, _ := filepath.Abs(dir)
		oldJSON, _ := json.Marshal(previous.Manifest)
		newJSON, _ := json.Marshal(manifest)
		if previous.Source != "" || oldDir != newDir || previous.Version != manifest.Version || string(oldJSON) == string(newJSON) {
			m.mu.Unlock()
			return nil
		}
		m.mu.Unlock()
		if m.CanUpdate == nil {
			return errors.New("bundled declaration refresh requires a stopped-server guard")
		}
		if err := m.CanUpdate(manifest.ID); err != nil {
			return err
		}
	} else {
		m.mu.Unlock()
	}
	record := previous
	if !exists {
		record = Record{Version: manifest.Version, Status: "installed", Directory: dir, UpdatePolicy: UpdatePolicy{IntervalHours: 24}}
	}
	record.Manifest = manifest
	record.UI = manifest.UI
	m.mu.Lock()
	m.state.Records[manifest.ID] = record
	if err := m.save(); err != nil {
		if exists {
			m.state.Records[manifest.ID] = previous
		} else {
			delete(m.state.Records, manifest.ID)
		}
		m.mu.Unlock()
		return err
	}
	m.mu.Unlock()
	if oldHost != nil {
		if err := oldHost.Close(); err != nil {
			m.mu.Lock()
			m.state.Records[manifest.ID] = previous
			rollbackErr := m.save()
			m.mu.Unlock()
			return fmt.Errorf("close previous builtin: %w; inventory rollback: %v", err, rollbackErr)
		}
	}
	host := NewHost(manifest, dir)
	if m.ConfigureHost != nil {
		m.ConfigureHost(host)
	}
	m.mu.Lock()
	m.hosts[manifest.ID] = host
	m.mu.Unlock()
	return nil
}

var identifier = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,127}$`)
var semver = regexp.MustCompile(`^v?(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(?:\+[0-9A-Za-z.-]+)?$`)

func repositoryPath(repository string) (string, error) {
	u, e := url.Parse(repository)
	if e != nil || u.Scheme != "https" || u.Host != "github.com" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("expected canonical https GitHub repository URL")
	}
	p := strings.TrimSuffix(strings.Trim(u.Path, "/"), ".git")
	parts := strings.Split(p, "/")
	if len(parts) != 2 || !identifier.MatchString(strings.ToLower(parts[0])) || !identifier.MatchString(strings.ToLower(parts[1])) {
		return "", errors.New("invalid GitHub repository")
	}
	return p, nil
}

type releaseAsset struct {
	Name   string `json:"name"`
	URL    string `json:"browser_download_url"`
	APIURL string `json:"url"`
}
type release struct {
	Tag        string         `json:"tag_name"`
	Draft      bool           `json:"draft"`
	Prerelease bool           `json:"prerelease"`
	Assets     []releaseAsset `json:"assets"`
}

func (m *Manager) fetch(ctx context.Context, address string, limit int64, accept string) ([]byte, error) {
	u, e := url.Parse(address)
	if e != nil {
		return nil, errors.New("invalid download URL")
	}
	if u.Scheme != "https" && !strings.HasPrefix(m.APIBase, "http://127.0.0.1:") {
		return nil, errors.New("HTTPS required")
	}
	req, e := http.NewRequestWithContext(ctx, "GET", address, nil)
	if e != nil {
		return nil, e
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("User-Agent", "NaviServer-plugin-manager")
	m.mu.Lock()
	token := m.token
	m.mu.Unlock()
	api, _ := url.Parse(m.APIBase)
	if token != "" && u.Host == api.Host {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, e := m.Client.Do(req)
	if e != nil {
		return nil, errors.New("plugin download request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("plugin download HTTP %d", resp.StatusCode)
	}
	b, e := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if e != nil {
		return nil, errors.New("plugin download read failed")
	}
	if int64(len(b)) > limit {
		return nil, errors.New("plugin download exceeds limit")
	}
	return b, nil
}
func (m *Manager) resolve(ctx context.Context, repo, version string) (release, error) {
	p, e := repositoryPath(repo)
	if e != nil {
		return release{}, e
	}
	suffix := "latest"
	if version != "" {
		if !sdk.VersionMatches(strings.TrimPrefix(version, "v"), "*") {
			return release{}, errors.New("semantic version required")
		}
		suffix = "tags/" + url.PathEscape(version)
	}
	b, e := m.fetch(ctx, m.APIBase+"/repos/"+p+"/releases/"+suffix, 2<<20, "application/vnd.github+json")
	if e != nil {
		return release{}, e
	}
	var r release
	if e = json.Unmarshal(b, &r); e != nil {
		return r, e
	}
	if r.Draft || !sdk.VersionMatches(strings.TrimPrefix(r.Tag, "v"), "*") || version == "" && (r.Prerelease || !semver.MatchString(r.Tag)) {
		return r, errors.New("eligible release required; prerelease selection must be explicit")
	}
	return r, nil
}
func assetURL(a releaseAsset) string {
	if a.APIURL != "" {
		return a.APIURL
	}
	return a.URL
}
func packageAssets(rel release) (releaseAsset, releaseAsset, error) {
	var packageAsset, checksumAsset releaseAsset
	version := strings.TrimPrefix(rel.Tag, "v")
	suffix := "_" + version + "_" + runtime.GOOS + "_" + runtime.GOARCH + ".zip"
	packageCount := 0
	for _, asset := range rel.Assets {
		if strings.HasSuffix(asset.Name, suffix) {
			packageAsset = asset
			packageCount++
		}
	}
	if packageCount != 1 {
		return releaseAsset{}, releaseAsset{}, errors.New("release must contain exactly one package for this version and host")
	}
	checksumCount := 0
	for _, asset := range rel.Assets {
		if asset.Name == packageAsset.Name+".sha256" {
			checksumAsset = asset
			checksumCount++
		}
	}
	if checksumCount != 1 {
		return releaseAsset{}, releaseAsset{}, errors.New("package must contain exactly one SHA256 companion")
	}
	return packageAsset, checksumAsset, nil
}
func (m *Manager) Install(ctx context.Context, repo, version string) (*Record, error) {
	return m.install(ctx, "", repo, version)
}
func (m *Manager) Update(ctx context.Context, id, version string) (*Record, error) {
	m.mu.Lock()
	r, ok := m.state.Records[id]
	m.mu.Unlock()
	if !ok {
		return nil, errors.New("plugin not installed")
	}
	if r.Source == "" {
		return nil, errors.New("builtin plugin needs a published source to update")
	}
	return m.install(ctx, id, r.Source, version)
}
func (m *Manager) install(ctx context.Context, expected, repo, version string) (*Record, error) {
	rel, e := m.resolve(ctx, repo, version)
	if e != nil {
		return nil, e
	}
	zipAsset, checksum, e := packageAssets(rel)
	if e != nil {
		return nil, e
	}
	b, e := m.fetch(ctx, assetURL(zipAsset), 256<<20, "application/octet-stream")
	if e != nil {
		return nil, e
	}
	sum, e := m.fetch(ctx, assetURL(checksum), 4096, "application/octet-stream")
	if e != nil {
		return nil, e
	}
	fields := strings.Fields(string(sum))
	digest := sha256.Sum256(b)
	if len(fields) == 0 || !strings.EqualFold(fields[0], hex.EncodeToString(digest[:])) {
		return nil, errors.New("package checksum mismatch")
	}
	stage, e := os.MkdirTemp(m.root, ".stage-")
	if e != nil {
		return nil, e
	}
	defer os.RemoveAll(stage)
	manifest, e := extractPackage(b, stage)
	if e != nil {
		return nil, e
	}
	if expected != "" && manifest.ID != expected {
		return nil, errors.New("package identity mismatch")
	}
	if strings.TrimPrefix(manifest.Version, "v") != strings.TrimPrefix(rel.Tag, "v") {
		return nil, errors.New("manifest release version mismatch")
	}
	if zipAsset.Name != manifest.ID+"_"+strings.TrimPrefix(manifest.Version, "v")+"_"+runtime.GOOS+"_"+runtime.GOARCH+".zip" {
		return nil, errors.New("package filename does not match manifest identity")
	}
	done := m.Acquire(manifest.ID)
	defer done()
	m.typeMu.Lock()
	defer m.typeMu.Unlock()
	if e = m.recoverPluginTransactions(context.Background(), manifest.ID); e != nil {
		return nil, e
	}
	if e = m.validateManifestTypeIDs(manifest); e != nil {
		return nil, e
	}
	m.mu.Lock()
	old, exists := m.state.Records[manifest.ID]
	wasRemoved := m.state.Removed[manifest.ID]
	m.mu.Unlock()
	if expected == "" && exists {
		return nil, errors.New("plugin already installed")
	}
	if exists && m.CanUpdate != nil {
		if e = m.CanUpdate(manifest.ID); e != nil {
			m.mu.Lock()
			old.Deferred = e.Error()
			old.DeferredVersion = rel.Tag
			m.state.Records[manifest.ID] = old
			persistErr := m.save()
			m.mu.Unlock()
			if persistErr != nil {
				return nil, fmt.Errorf("cannot persist deferred update: %w", persistErr)
			}
			return nil, errors.New("plugin update deferred: servers or operations active")
		}
	}
	if exists && m.Snapshot == nil && sdk.VersionMatches(strings.TrimPrefix(old.Version, "v"), ">"+strings.TrimPrefix(manifest.Version, "v")) {
		return nil, errors.New("downgrade requires a supported data snapshot/restore callback")
	}
	if exists && m.Snapshot != nil && m.RecoverSnapshot == nil {
		return nil, errors.New("plugin snapshot recovery callback is required for package updates")
	}
	dest := filepath.Join(m.root, "packages", manifest.ID, manifest.Version)
	if _, e = os.Stat(dest); e == nil {
		if exists && old.Version == manifest.Version {
			return nil, errors.New("plugin version already installed")
		}
		// An interrupted activation may leave an unreferenced version directory.
		// The freshly verified package replaces it; never touch the active version.
		if e = os.RemoveAll(dest); e != nil {
			return nil, e
		}
	}
	r := Record{Manifest: manifest, Source: repo, Version: manifest.Version, Status: "installed", Directory: dest, UI: manifest.UI, UpdatePolicy: UpdatePolicy{IntervalHours: 24}}
	if exists {
		r.UpdatePolicy = old.UpdatePolicy
	}
	id, e := newActivationID()
	if e != nil {
		return nil, e
	}
	journal := activationJournal{SchemaVersion: 1, ID: id, PluginID: manifest.ID, Candidate: r, PreviousRemoved: wasRemoved}
	if exists {
		previous := old
		journal.Previous = &previous
		if m.Snapshot != nil {
			journal.Snapshot = &ActivationSnapshotRef{ID: id, PluginID: manifest.ID, FromVersion: old.Version, ToVersion: manifest.Version}
		}
	}
	if e = m.writeActivationJournal(journal); e != nil {
		return nil, fmt.Errorf("persist plugin activation journal: %w", e)
	}
	var snapshot *ActivationSnapshot
	if journal.Snapshot != nil {
		snapshot, e = m.Snapshot(ctx, manifest.ID, old.Version, manifest.Version, id)
		if e != nil {
			recoveryErr := m.RecoverSnapshot(context.Background(), *journal.Snapshot, false)
			if recoveryErr == nil {
				recoveryErr = m.removeActivationJournal(id)
			}
			return nil, errors.Join(fmt.Errorf("plugin data snapshot: %w", e), recoveryErr)
		}
		if snapshot == nil || snapshot.ID != id || snapshot.Commit == nil || snapshot.Rollback == nil || snapshot.Finalize == nil {
			recoveryErr := m.RecoverSnapshot(context.Background(), *journal.Snapshot, false)
			if recoveryErr == nil {
				recoveryErr = m.removeActivationJournal(id)
			}
			return nil, errors.Join(errors.New("snapshot must provide a durable ID, commit, rollback and finalize"), recoveryErr)
		}
	}
	failActivation := func(cause error, candidate *Host) (*Record, error) {
		if candidate != nil {
			if closeErr := candidate.Close(); closeErr != nil {
				m.mu.Lock()
				m.activationBlocked[manifest.ID] = true
				m.hosts[manifest.ID] = candidate
				m.mu.Unlock()
				return nil, errors.Join(cause, fmt.Errorf("candidate shutdown: %w", closeErr))
			}
		}
		rollbackJournal := journal
		if snapshot != nil {
			if rollbackErr := snapshot.Rollback(); rollbackErr == nil {
				rollbackJournal.Snapshot = nil
			} else {
				cause = errors.Join(cause, fmt.Errorf("data rollback failed: %w", rollbackErr))
			}
		}
		return nil, errors.Join(cause, m.recoverActivationTransaction(context.Background(), rollbackJournal))
	}
	if e = os.MkdirAll(filepath.Dir(dest), 0700); e != nil {
		return failActivation(e, nil)
	}
	if e = os.Rename(stage, dest); e != nil {
		return failActivation(e, nil)
	}
	m.mu.Lock()
	previous := m.hosts[manifest.ID]
	m.mu.Unlock()
	h := NewHost(manifest, dest)
	if m.ConfigureHost != nil {
		m.ConfigureHost(h)
	}
	if previous != nil {
		if e = previous.Close(); e != nil {
			closeErr := h.Close()
			m.mu.Lock()
			m.activationBlocked[manifest.ID] = true
			m.mu.Unlock()
			return nil, errors.Join(fmt.Errorf("stop previous plugin; activation recovery requires daemon restart: %w", e), closeErr)
		}
	}
	if snapshot != nil && snapshot.Activate != nil {
		if e = snapshot.Activate(); e != nil {
			return failActivation(fmt.Errorf("prepare plugin data for activation: %w", e), h)
		}
	}
	var ack any
	if e = h.Call(ctx, "handshake", map[string]any{"protocolMajor": sdk.ProtocolMajor}, &ack); e != nil {
		return failActivation(fmt.Errorf("plugin activation handshake failed: %w", e), h)
	}
	if snapshot != nil {
		if e = snapshot.Commit(); e != nil {
			return failActivation(fmt.Errorf("plugin data snapshot commit: %w", e), h)
		}
	}
	m.mu.Lock()
	m.state.Records[manifest.ID] = r
	delete(m.state.Removed, manifest.ID)
	if e = m.save(); e != nil {
		m.mu.Unlock()
		return failActivation(e, h)
	}
	m.mu.Unlock()
	journal.Complete = true
	if e = m.writeActivationJournal(journal); e != nil {
		return failActivation(fmt.Errorf("persist plugin activation success: %w", e), h)
	}
	m.mu.Lock()
	m.hosts[manifest.ID] = h
	m.mu.Unlock()
	if snapshot != nil {
		if e = snapshot.Finalize(); e != nil {
			return &r, nil
		}
	}
	if e = m.removeActivationJournal(id); e != nil {
		return &r, nil
	}
	return &r, nil
}
func extractPackage(b []byte, dir string) (sdk.Manifest, error) {
	var m sdk.Manifest
	z, e := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if e != nil {
		return m, e
	}
	if len(z.File) > 10000 {
		return m, errors.New("too many archive entries")
	}
	const maxExpandedPackageSize uint64 = 512 << 20
	var declaredTotal, extractedTotal uint64
	seen := map[string]bool{}
	for _, f := range z.File {
		name := f.Name
		trimmed := strings.TrimSuffix(name, "/")
		if trimmed == "" || trimmed == "." || strings.Contains(name, "\\") || path.IsAbs(name) || strings.Contains(name, ":") || path.Clean(name) != trimmed || strings.HasPrefix(name, "../") || name == ".." || seen[trimmed] {
			return m, errors.New("unsafe or duplicate archive path")
		}
		seen[trimmed] = true
		if f.Mode()&os.ModeSymlink != 0 || (!f.FileInfo().IsDir() && !f.Mode().IsRegular()) {
			return m, errors.New("archive special file forbidden")
		}
		if f.UncompressedSize64 > maxExpandedPackageSize-declaredTotal {
			return m, errors.New("expanded package exceeds limit")
		}
		declaredTotal += f.UncompressedSize64
		target := filepath.Join(dir, filepath.FromSlash(name))
		if f.FileInfo().IsDir() {
			if e = os.MkdirAll(target, 0700); e != nil {
				return m, e
			}
			continue
		}
		if e = os.MkdirAll(filepath.Dir(target), 0700); e != nil {
			return m, e
		}
		src, e := f.Open()
		if e != nil {
			return m, e
		}
		dst, e := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
		if e != nil {
			src.Close()
			return m, e
		}
		remaining := int64(maxExpandedPackageSize - extractedTotal)
		var written int64
		written, e = io.Copy(dst, io.LimitReader(src, remaining+1))
		extractedTotal += uint64(written)
		if extractedTotal > maxExpandedPackageSize {
			e = errors.New("expanded package exceeds limit")
		}
		src.Close()
		ce := dst.Close()
		if e == nil {
			e = ce
		}
		if e != nil {
			return m, e
		}
	}
	raw, e := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if e != nil {
		return m, errors.New("root manifest.json required")
	}
	if e = json.Unmarshal(raw, &m); e != nil {
		return m, e
	}
	if !identifier.MatchString(m.ID) || !sdk.VersionMatches(m.Version, "*") || m.SchemaVersion != sdk.SchemaVersion || m.ProtocolMajor != sdk.ProtocolMajor {
		return m, errors.New("invalid manifest identity/version/contract")
	}
	if e = sdk.ValidateManifest(m); e != nil {
		return m, e
	}
	if updater.CurrentVersion != "dev" && !sdk.VersionMatches(strings.TrimPrefix(updater.CurrentVersion, "v"), m.NaviServerRange) {
		return m, errors.New("incompatible NaviServer version")
	}
	if e = ValidateHostPlatform(m); e != nil {
		return m, e
	}
	supported := false
	for _, p := range m.Platforms {
		if p.OS == runtime.GOOS && p.Arch == runtime.GOARCH {
			supported = true
		}
	}
	if !supported {
		return m, errors.New("unsupported plugin platform")
	}
	paths := []string{m.EntryPoint}
	for _, u := range m.UI {
		paths = append(paths, u.Path)
		paths = append(paths, u.Resources...)
	}
	for _, p := range paths {
		if p == "" || p == "." || path.IsAbs(p) || strings.ContainsAny(p, "\\:") || path.Clean(p) != p || p == ".." || strings.HasPrefix(p, "../") {
			return m, errors.New("invalid manifest resource path")
		}
		info, e := os.Stat(filepath.Join(dir, filepath.FromSlash(p)))
		if e != nil || !info.Mode().IsRegular() {
			return m, errors.New("missing manifest resource")
		}
	}
	if e = validateManifestIcons(m, dir); e != nil {
		return m, e
	}
	return m, nil
}

// RetryDeferred replays only a previously chosen package version, not interrupted game operations.
// The update path rechecks server/operation guards under the same plugin lease.
func (m *Manager) RetryDeferred(ctx context.Context) error {
	var failures []error
	for _, record := range m.List() {
		if record.DeferredVersion == "" || record.Source == "" {
			continue
		}
		if _, err := m.Update(ctx, record.Manifest.ID, record.DeferredVersion); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}
func (m *Manager) RunUpdates(ctx context.Context) {
	m.runUpdates(ctx, time.Minute)
}

func (m *Manager) runUpdates(ctx context.Context, pollInterval time.Duration) {
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	last := map[string]time.Time{}
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			for _, r := range m.List() {
				if r.DeferredVersion != "" {
					if m.CanUpdate == nil || m.CanUpdate(r.Manifest.ID) == nil {
						_, _ = m.Update(ctx, r.Manifest.ID, r.DeferredVersion)
					}
					continue
				}
				if !r.UpdatePolicy.Automatic || r.Source == "" || time.Since(last[r.Manifest.ID]) < time.Duration(r.UpdatePolicy.IntervalHours)*time.Hour {
					continue
				}
				last[r.Manifest.ID] = time.Now()
				rel, e := m.resolve(ctx, r.Source, "")
				if e != nil {
					continue
				}
				old, next := semver.FindStringSubmatch(r.Version), semver.FindStringSubmatch(rel.Tag)
				if len(old) != 4 || len(next) != 4 || old[1] != next[1] || !newerVersion(r.Version, rel.Tag) {
					continue
				}
				_, _ = m.Update(ctx, r.Manifest.ID, rel.Tag)
			}
		}
	}
}

func newerVersion(old, next string) bool {
	oldVersion, nextVersion := strings.TrimPrefix(old, "v"), strings.TrimPrefix(next, "v")
	if !sdk.VersionMatches(oldVersion, "*") || !sdk.VersionMatches(nextVersion, "*") {
		return false
	}
	a, b := semver.FindStringSubmatch(old), semver.FindStringSubmatch(next)
	if len(a) != 4 || len(b) != 4 || a[1] != b[1] {
		return false
	}
	for i := 2; i < 4; i++ {
		if cmp := compareNumericVersion(a[i], b[i]); cmp != 0 {
			return cmp < 0
		}
	}
	return false
}
