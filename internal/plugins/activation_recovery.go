package plugins

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	sdk "github.com/andre-carbajal/naviserver-plugin-sdk"
)

type activationJournal struct {
	SchemaVersion   int                    `json:"schemaVersion"`
	ID              string                 `json:"id"`
	PluginID        string                 `json:"pluginId"`
	Previous        *Record                `json:"previous,omitempty"`
	PreviousRemoved bool                   `json:"previousRemoved"`
	Candidate       Record                 `json:"candidate"`
	Snapshot        *ActivationSnapshotRef `json:"snapshot,omitempty"`
	Complete        bool                   `json:"complete"`
}

func newActivationID() (string, error) {
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(value[:]), nil
}

func (m *Manager) activationJournalPath(id string) string {
	return filepath.Join(m.root, "transactions", id+".json")
}

func validActivationID(id string) bool {
	if len(id) != 32 {
		return false
	}
	_, err := hex.DecodeString(id)
	return err == nil
}

func (m *Manager) writeActivationJournal(j activationJournal) error {
	if !validActivationID(j.ID) || !identifier.MatchString(j.PluginID) || j.Candidate.Manifest.ID != j.PluginID || !sdk.VersionMatches(j.Candidate.Version, "*") || j.SchemaVersion != 1 {
		return errors.New("invalid plugin activation journal")
	}
	if j.Previous != nil && (j.Previous.Manifest.ID != j.PluginID || !sdk.VersionMatches(j.Previous.Version, "*")) {
		return errors.New("invalid previous plugin record in activation journal")
	}
	if j.Snapshot != nil && (j.Snapshot.ID != j.ID || j.Snapshot.PluginID != j.PluginID || !sdk.VersionMatches(j.Snapshot.FromVersion, "*") || !sdk.VersionMatches(j.Snapshot.ToVersion, "*")) {
		return errors.New("invalid plugin activation snapshot reference")
	}
	dir := filepath.Dir(m.activationJournalPath(j.ID))
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(j, "", "  ")
	if err != nil {
		return err
	}
	return atomicFile(m.activationJournalPath(j.ID), data)
}

func (m *Manager) readActivationJournals() ([]activationJournal, error) {
	dir := filepath.Join(m.root, "transactions")
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var result []activationJournal
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".transaction-") && entry.Type().IsRegular() {
			if err = os.Remove(filepath.Join(dir, name)); err != nil && !os.IsNotExist(err) {
				return nil, err
			}
			continue
		}
		if !strings.HasSuffix(name, ".json") {
			continue
		}
		if entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("activation journal is not a regular file: %s", name)
		}
		data, readErr := os.ReadFile(filepath.Join(dir, name))
		if readErr != nil {
			return nil, readErr
		}
		var journal activationJournal
		if readErr = json.Unmarshal(data, &journal); readErr != nil {
			return nil, fmt.Errorf("read activation journal %s: %w", name, readErr)
		}
		if !validActivationID(journal.ID) || name != journal.ID+".json" || journal.SchemaVersion != 1 || !identifier.MatchString(journal.PluginID) || journal.Candidate.Manifest.ID != journal.PluginID || !sdk.VersionMatches(journal.Candidate.Version, "*") {
			return nil, fmt.Errorf("invalid activation journal %s", name)
		}
		if journal.Previous != nil && (journal.Previous.Manifest.ID != journal.PluginID || !sdk.VersionMatches(journal.Previous.Version, "*")) {
			return nil, fmt.Errorf("invalid previous plugin record in activation journal %s", name)
		}
		if journal.Snapshot != nil && (journal.Snapshot.ID != journal.ID || journal.Snapshot.PluginID != journal.PluginID || !sdk.VersionMatches(journal.Snapshot.FromVersion, "*") || !sdk.VersionMatches(journal.Snapshot.ToVersion, "*")) {
			return nil, fmt.Errorf("invalid snapshot reference in activation journal %s", name)
		}
		result = append(result, journal)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result, nil
}

func sameActivationRecord(left Record, leftOK bool, right *Record) bool {
	if right == nil {
		return !leftOK
	}
	return leftOK && left.Manifest.ID == right.Manifest.ID && left.Version == right.Version && filepath.Clean(left.Directory) == filepath.Clean(right.Directory)
}

func (m *Manager) removeActivationJournal(id string) error {
	err := os.Remove(m.activationJournalPath(id))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

func (m *Manager) recoverActivationTransaction(ctx context.Context, journal activationJournal) error {
	m.mu.Lock()
	if m.activationBlocked[journal.PluginID] {
		m.mu.Unlock()
		return errors.New("plugin host did not stop cleanly; restart the daemon before activation recovery")
	}
	current, currentOK := m.state.Records[journal.PluginID]
	candidateOK := sameActivationRecord(current, currentOK, &journal.Candidate)
	previousOK := sameActivationRecord(current, currentOK, journal.Previous)
	m.mu.Unlock()

	if journal.Complete {
		if !candidateOK {
			return fmt.Errorf("completed activation %s does not match plugin inventory", journal.ID)
		}
		info, err := os.Stat(journal.Candidate.Directory)
		if err != nil {
			return fmt.Errorf("completed plugin package is unavailable: %w", err)
		}
		if !info.IsDir() {
			return errors.New("completed plugin package path is not a directory")
		}
		if journal.Snapshot != nil {
			if m.RecoverSnapshot == nil {
				return errors.New("plugin snapshot recovery callback unavailable")
			}
			if err := m.RecoverSnapshot(ctx, *journal.Snapshot, true); err != nil {
				return fmt.Errorf("finalize plugin data snapshot: %w", err)
			}
		}
		if err := m.removeActivationJournal(journal.ID); err != nil {
			return err
		}
		m.mu.Lock()
		delete(m.activationBlocked, journal.PluginID)
		m.mu.Unlock()
		return nil
	}
	if !candidateOK && !previousOK {
		return fmt.Errorf("interrupted activation %s does not match plugin inventory", journal.ID)
	}

	m.mu.Lock()
	host := m.hosts[journal.PluginID]
	m.mu.Unlock()
	if host != nil {
		if err := host.Close(); err != nil {
			return fmt.Errorf("close plugin host before activation recovery: %w", err)
		}
	}
	if journal.Snapshot != nil {
		if m.RecoverSnapshot == nil {
			return errors.New("plugin snapshot recovery callback unavailable")
		}
		if err := m.RecoverSnapshot(ctx, *journal.Snapshot, false); err != nil {
			return fmt.Errorf("restore plugin data after interrupted activation: %w", err)
		}
	}

	m.mu.Lock()
	prior, hadPrior := m.state.Records[journal.PluginID]
	removed, hadRemoved := m.state.Removed[journal.PluginID]
	if journal.Previous == nil {
		delete(m.state.Records, journal.PluginID)
	} else {
		m.state.Records[journal.PluginID] = *journal.Previous
	}
	if journal.PreviousRemoved {
		m.state.Removed[journal.PluginID] = true
	} else {
		delete(m.state.Removed, journal.PluginID)
	}
	if err := m.save(); err != nil {
		if hadPrior {
			m.state.Records[journal.PluginID] = prior
		} else {
			delete(m.state.Records, journal.PluginID)
		}
		if hadRemoved {
			m.state.Removed[journal.PluginID] = removed
		} else {
			delete(m.state.Removed, journal.PluginID)
		}
		m.mu.Unlock()
		return fmt.Errorf("restore plugin inventory after interrupted activation: %w", err)
	}
	delete(m.hosts, journal.PluginID)
	delete(m.activationBlocked, journal.PluginID)
	m.mu.Unlock()

	if err := m.removeUnreferencedCandidate(journal); err != nil {
		return err
	}
	if journal.Previous != nil {
		restored := NewHost(journal.Previous.Manifest, journal.Previous.Directory)
		if m.ConfigureHost != nil {
			m.ConfigureHost(restored)
		}
		handshakeCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		var ack any
		err := restored.Call(handshakeCtx, "handshake", map[string]any{"protocolMajor": sdk.ProtocolMajor}, &ack)
		cancel()
		if err != nil {
			_ = restored.Close()
			return fmt.Errorf("previous plugin recovery: %w", err)
		}
		m.mu.Lock()
		m.hosts[journal.PluginID] = restored
		m.mu.Unlock()
	}
	return m.removeActivationJournal(journal.ID)
}

func (m *Manager) removeUnreferencedCandidate(journal activationJournal) error {
	root, err := filepath.Abs(filepath.Join(m.root, "packages", journal.PluginID, journal.Candidate.Version))
	if err != nil {
		return err
	}
	candidate := journal.Candidate.Directory
	if candidate == "" {
		candidate = root
	}
	candidate, err = filepath.Abs(candidate)
	if err != nil || filepath.Clean(candidate) != filepath.Clean(root) {
		return errors.New("refusing to remove an activation path outside its package directory")
	}
	if journal.Previous != nil {
		previous, absErr := filepath.Abs(journal.Previous.Directory)
		if absErr == nil && filepath.Clean(previous) == filepath.Clean(candidate) {
			return nil
		}
	}
	m.mu.Lock()
	for _, record := range m.state.Records {
		used, absErr := filepath.Abs(record.Directory)
		if absErr == nil && filepath.Clean(used) == filepath.Clean(candidate) {
			m.mu.Unlock()
			return fmt.Errorf("refusing to remove referenced plugin package %s", candidate)
		}
	}
	m.mu.Unlock()
	if err = os.RemoveAll(candidate); err != nil {
		return fmt.Errorf("remove interrupted plugin candidate: %w", err)
	}
	return nil
}

// RecoverTransactions runs before package hosts or the server API are exposed.
func (m *Manager) RecoverTransactions(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	journals, err := m.readActivationJournals()
	if err != nil {
		return err
	}
	for _, journal := range journals {
		unlock := m.Acquire(journal.PluginID)
		m.typeMu.Lock()
		err = m.recoverActivationTransaction(ctx, journal)
		m.typeMu.Unlock()
		unlock()
		if err != nil {
			return fmt.Errorf("recover plugin %s activation: %w", journal.PluginID, err)
		}
	}
	return nil
}

func (m *Manager) recoverPluginTransactions(ctx context.Context, pluginID string) error {
	journals, err := m.readActivationJournals()
	if err != nil {
		return err
	}
	for _, journal := range journals {
		if journal.PluginID == pluginID {
			if err = m.recoverActivationTransaction(ctx, journal); err != nil {
				return fmt.Errorf("recover plugin %s activation: %w", pluginID, err)
			}
		}
	}
	return nil
}
