package plugins

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"naviserver/internal/logging"
	gamerecipes "naviserver/internal/recipes"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	sdk "github.com/andre-carbajal/naviserver-plugin-sdk"
)

type UpdatePolicy struct {
	Automatic     bool `json:"automatic"`
	IntervalHours int  `json:"intervalHours"`
}

type PluginUpdateStatus struct {
	PluginID        string `json:"pluginId"`
	CurrentVersion  string `json:"currentVersion"`
	LatestVersion   string `json:"latestVersion,omitempty"`
	UpdateAvailable bool   `json:"updateAvailable"`
	CheckedAt       string `json:"checkedAt,omitempty"`
	Error           string `json:"error,omitempty"`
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
	Snapshot            func(context.Context, string, string, string, string) (*ActivationSnapshot, error)
	RecoverSnapshot     func(context.Context, ActivationSnapshotRef, bool) error
	InventoryStore      InventoryStore
	root                string
	mu                  sync.Mutex
	typeMu              sync.Mutex
	state               inventory
	hosts               map[string]*Host
	activationBlocked   map[string]bool
	recipeStore         *gamerecipes.Store
	leases              map[string]*sync.Mutex
	required            map[string]bool
	updateChecks        map[string]PluginUpdateStatus
	checkUpdatesEnabled bool
	checkIntervalHours  int
	updateConfigCh      chan struct{}
	token               string
	ConfigureHost       func(*Host)
	CanRemove           func(string) error
	CanUpdate           func(string) error
	Client              *http.Client
	APIBase             string
}

func NewManager(root string) (*Manager, error) {
	if err := os.MkdirAll(root, 0700); err != nil {
		return nil, err
	}
	m := &Manager{root: root, hosts: map[string]*Host{}, activationBlocked: map[string]bool{}, leases: map[string]*sync.Mutex{}, updateChecks: map[string]PluginUpdateStatus{}, checkUpdatesEnabled: true, checkIntervalHours: 24, updateConfigCh: make(chan struct{}, 1), state: inventory{Records: map[string]Record{}, Removed: map[string]bool{}}, APIBase: "https://api.github.com"}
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
	rs := make([]Record, 0, len(m.state.Records))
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
	h := m.hosts[id]
	delete(m.hosts, id)
	delete(m.updateChecks, id)
	m.mu.Unlock()
	if h != nil {
		h.Close()
	}
	m.mu.Lock()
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

// RegisterSeeded registers a seeded official plugin package from disk while
// attaching its canonical remote repository source for future updates.
// It respects removal tombstones for non-required plugins, backfills missing
// Source on legacy installations, refuses to downgrade newer installed versions,
// and safely upgrades when the seeded version is newer.
func (m *Manager) RegisterSeeded(manifest sdk.Manifest, dir, source string) error {
	if source != "" {
		repoPath, err := repositoryPath(source)
		if err != nil {
			return err
		}
		source = "https://github.com/" + repoPath
	}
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
	if m.state.Removed[manifest.ID] && !m.required[manifest.ID] {
		m.mu.Unlock()
		return nil
	}
	previous, exists := m.state.Records[manifest.ID]
	oldHost := m.hosts[manifest.ID]
	if exists {
		backfilled := false
		updatedPrevious := previous
		if updatedPrevious.Source == "" && source != "" {
			updatedPrevious.Source = source
			backfilled = true
		}
		isNewer := sdk.VersionMatches(
			strings.TrimPrefix(manifest.Version, "v"),
			">"+strings.TrimPrefix(previous.Version, "v"),
		)
		if !isNewer {
			if backfilled {
				m.state.Records[manifest.ID] = updatedPrevious
				if err := m.save(); err != nil {
					m.state.Records[manifest.ID] = previous
					m.mu.Unlock()
					return err
				}
			}
			m.mu.Unlock()
			return nil
		}
		if backfilled {
			m.state.Records[manifest.ID] = updatedPrevious
			if err := m.save(); err != nil {
				m.state.Records[manifest.ID] = previous
				m.mu.Unlock()
				return err
			}
			previous = updatedPrevious
		}
		m.mu.Unlock()
		if m.CanUpdate != nil {
			if err := m.CanUpdate(manifest.ID); err != nil {
				logging.Component("plugin").Warn("seeded plugin upgrade deferred while servers are active", "plugin", manifest.ID, "from", previous.Version, "to", manifest.Version, "err", err)
				m.mu.Lock()
				deferred := m.state.Records[manifest.ID]
				deferred.Deferred = err.Error()
				deferred.DeferredVersion = manifest.Version
				m.state.Records[manifest.ID] = deferred
				_ = m.save()
				m.mu.Unlock()
				return nil
			}
		}
		record := previous
		record.Manifest = manifest
		record.Version = manifest.Version
		record.Directory = dir
		record.UI = manifest.UI
		record.Status = "installed"
		record.Deferred = ""
		record.DeferredVersion = ""
		if record.Source == "" && source != "" {
			record.Source = source
		}
		m.mu.Lock()
		m.state.Records[manifest.ID] = record
		if err := m.save(); err != nil {
			m.state.Records[manifest.ID] = previous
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
				return fmt.Errorf("close previous seeded plugin: %w; inventory rollback: %v", err, rollbackErr)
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
	record := Record{
		Manifest:     manifest,
		Source:       source,
		Version:      manifest.Version,
		Status:       "installed",
		Directory:    dir,
		UI:           manifest.UI,
		UpdatePolicy: UpdatePolicy{IntervalHours: 24},
	}
	wasRemoved := m.state.Removed[manifest.ID]
	m.state.Records[manifest.ID] = record
	delete(m.state.Removed, manifest.ID)
	if err := m.save(); err != nil {
		delete(m.state.Records, manifest.ID)
		if wasRemoved {
			m.state.Removed[manifest.ID] = true
		}
		m.mu.Unlock()
		return err
	}
	m.mu.Unlock()
	host := NewHost(manifest, dir)
	if m.ConfigureHost != nil {
		m.ConfigureHost(host)
	}
	m.mu.Lock()
	m.hosts[manifest.ID] = host
	m.mu.Unlock()
	return nil
}

func (m *Manager) Install(ctx context.Context, repo, version string) (*Record, error) {
	return m.install(ctx, "", repo, version, nil)
}

func (m *Manager) InstallWithProgress(ctx context.Context, repo, version string, onProgress func(percent float64, message string)) (*Record, error) {
	return m.install(ctx, "", repo, version, onProgress)
}

func (m *Manager) Update(ctx context.Context, id, version string) (*Record, error) {
	return m.UpdateWithProgress(ctx, id, version, nil)
}

func (m *Manager) UpdateWithProgress(ctx context.Context, id, version string, onProgress func(percent float64, message string)) (*Record, error) {
	m.mu.Lock()
	r, ok := m.state.Records[id]
	m.mu.Unlock()
	if !ok {
		return nil, errors.New("plugin not installed")
	}
	if r.Source == "" {
		return nil, errors.New("builtin plugin needs a published source to update")
	}
	return m.install(ctx, id, r.Source, version, onProgress)
}

func (m *Manager) install(ctx context.Context, expected, repo, version string, onProgress func(percent float64, message string)) (*Record, error) {
	report := func(pct float64, msg string) {
		if onProgress != nil {
			onProgress(pct, msg)
		}
	}
	report(5, "Downloading plugin")
	rel, e := m.resolve(ctx, repo, version)
	if e != nil {
		return nil, e
	}
	zipAsset, checksum, e := packageAssets(rel)
	if e != nil {
		return nil, e
	}
	lastReported := -1
	b, e := m.fetchWithProgress(ctx, assetURL(zipAsset), 256<<20, "application/octet-stream", func(readBytes, totalBytes int64) {
		if totalBytes > 0 {
			pct := 10 + int(float64(readBytes)/float64(totalBytes)*70)
			if pct > 80 {
				pct = 80
			}
			if pct-lastReported >= 5 {
				lastReported = pct
				report(float64(pct), "Downloading plugin")
			}
		}
	})
	if e != nil {
		return nil, e
	}
	report(85, "Verifying plugin package")
	sum, e := m.fetch(ctx, assetURL(checksum), 4096, "application/octet-stream")
	if e != nil {
		return nil, e
	}
	fields := strings.Fields(string(sum))
	digest := sha256.Sum256(b)
	if len(fields) == 0 || !strings.EqualFold(fields[0], hex.EncodeToString(digest[:])) {
		return nil, errors.New("package checksum mismatch")
	}
	report(90, "Extracting plugin")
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
	report(95, "Starting plugin")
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
	if m.updateChecks != nil {
		delete(m.updateChecks, manifest.ID)
	}
	m.mu.Unlock()
	if snapshot != nil {
		if e = snapshot.Finalize(); e != nil {
			logging.Component("plugin").Warn("plugin snapshot finalize failed after activation", "plugin", manifest.ID, "version", manifest.Version, "err", e)
			return &r, nil
		}
	}
	if e = m.removeActivationJournal(id); e != nil {
		logging.Component("plugin").Warn("failed to remove plugin activation journal", "plugin", manifest.ID, "activation", id, "err", e)
		return &r, nil
	}
	return &r, nil
}

func (m *Manager) CachedUpdateStatuses() []PluginUpdateStatus {
	records := m.List()
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]PluginUpdateStatus, 0, len(records))
	for _, r := range records {
		if status, ok := m.updateChecks[r.Manifest.ID]; ok && status.CurrentVersion == r.Version {
			out = append(out, status)
			continue
		}
		out = append(out, PluginUpdateStatus{
			PluginID:       r.Manifest.ID,
			CurrentVersion: r.Version,
		})
	}
	return out
}

func (m *Manager) CheckUpdates(ctx context.Context, pluginID string) ([]PluginUpdateStatus, error) {
	records := m.List()
	results := make([]PluginUpdateStatus, 0, len(records))
	found := false
	for _, r := range records {
		if pluginID != "" && r.Manifest.ID != pluginID {
			continue
		}
		found = true
		if r.Source == "" {
			status := PluginUpdateStatus{
				PluginID:       r.Manifest.ID,
				CurrentVersion: r.Version,
				CheckedAt:      time.Now().UTC().Format(time.RFC3339),
			}
			m.storeUpdateCheck(status)
			results = append(results, status)
			continue
		}
		status := m.checkPluginUpdate(ctx, r)
		results = append(results, status)
	}
	if pluginID != "" && !found {
		return nil, errors.New("plugin not installed")
	}
	return results, nil
}

func (m *Manager) checkPluginUpdate(ctx context.Context, r Record) PluginUpdateStatus {
	status := PluginUpdateStatus{
		PluginID:       r.Manifest.ID,
		CurrentVersion: r.Version,
		CheckedAt:      time.Now().UTC().Format(time.RFC3339),
	}
	rel, err := m.resolve(ctx, r.Source, "")
	if err != nil {
		if ctx.Err() != nil {
			return status
		}
		status.Error = err.Error()
		m.storeUpdateCheck(status)
		return status
	}
	status.LatestVersion = rel.Tag
	old, next := semver.FindStringSubmatch(r.Version), semver.FindStringSubmatch(rel.Tag)
	if len(old) == 4 && len(next) == 4 && old[1] == next[1] && newerVersion(r.Version, rel.Tag) {
		status.UpdateAvailable = true
	}
	m.storeUpdateCheck(status)
	return status
}

func (m *Manager) storeUpdateCheck(status PluginUpdateStatus) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.updateChecks == nil {
		m.updateChecks = map[string]PluginUpdateStatus{}
	}
	m.updateChecks[status.PluginID] = status
}

func (m *Manager) SetUpdateCheckConfig(enabled bool, intervalHours int) {
	if intervalHours < 1 || intervalHours > 8760 {
		intervalHours = 24
	}
	m.mu.Lock()
	m.checkUpdatesEnabled = enabled
	m.checkIntervalHours = intervalHours
	ch := m.updateConfigCh
	m.mu.Unlock()
	if ch != nil {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

func (m *Manager) GetUpdateCheckConfig() (bool, int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	hours := m.checkIntervalHours
	if hours < 1 || hours > 8760 {
		hours = 24
	}
	return m.checkUpdatesEnabled, hours
}

func (m *Manager) RunUpdates(ctx context.Context) {
	m.runUpdates(ctx, time.Minute)
}

func (m *Manager) runUpdates(ctx context.Context, pollInterval time.Duration) {
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	last := map[string]time.Time{}
	log := logging.Component("plugin")
	step := func(forceCheck bool) {
		enabled, intervalHours := m.GetUpdateCheckConfig()
		interval := time.Duration(intervalHours) * time.Hour
		for _, r := range m.List() {
			if r.DeferredVersion != "" {
				if m.CanUpdate == nil || m.CanUpdate(r.Manifest.ID) == nil {
					if _, err := m.Update(ctx, r.Manifest.ID, r.DeferredVersion); err != nil {
						log.Warn("deferred plugin update failed", "plugin", r.Manifest.ID, "version", r.DeferredVersion, "err", err)
					} else {
						log.Info("deferred plugin update applied", "plugin", r.Manifest.ID, "version", r.DeferredVersion)
					}
				}
				continue
			}
			if !enabled || r.Source == "" {
				continue
			}
			if !forceCheck && !last[r.Manifest.ID].IsZero() && time.Since(last[r.Manifest.ID]) < interval {
				continue
			}
			last[r.Manifest.ID] = time.Now()
			status := m.checkPluginUpdate(ctx, r)
			if status.Error != "" {
				log.Warn("plugin update check failed", "plugin", r.Manifest.ID, "source", r.Source, "err", status.Error)
			}
		}
	}
	step(false)
	for {
		select {
		case <-ctx.Done():
			return
		case <-m.updateConfigCh:
			step(true)
		case <-ticker.C:
			step(false)
		}
	}
}
