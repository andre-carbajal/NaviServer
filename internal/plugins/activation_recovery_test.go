package plugins

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func simulateActivationCrash(t *testing.T, m *Manager, packages map[string][]byte, complete, withSnapshot bool) (activationJournal, string) {
	t.Helper()
	old := m.List()[0]
	oldHost, err := m.Get("activation")
	if err != nil {
		t.Fatal(err)
	}
	if err = oldHost.Close(); err != nil {
		t.Fatal(err)
	}
	stage, err := os.MkdirTemp(m.root, ".stage-crash-")
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := extractPackage(packages["2.0.0"], stage)
	if err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(m.root, "packages", manifest.ID, manifest.Version)
	if err = os.MkdirAll(filepath.Dir(destination), 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.Rename(stage, destination); err != nil {
		t.Fatal(err)
	}
	candidate := Record{Manifest: manifest, Source: activationRepository, Version: manifest.Version, Status: "installed", Directory: destination, UI: manifest.UI, UpdatePolicy: old.UpdatePolicy}
	candidateHost := NewHost(manifest, destination)
	var ack any
	if err = candidateHost.Call(context.Background(), "handshake", map[string]any{"protocolMajor": 1}, &ack); err != nil {
		t.Fatal(err)
	}
	if err = candidateHost.Close(); err != nil {
		t.Fatal(err)
	}
	id := strings.Repeat("a", 32)
	journal := activationJournal{SchemaVersion: 1, ID: id, PluginID: "activation", Previous: &old, Candidate: candidate, Complete: complete}
	if withSnapshot {
		journal.Snapshot = &ActivationSnapshotRef{ID: id, PluginID: "activation", FromVersion: old.Version, ToVersion: candidate.Version}
	}
	m.mu.Lock()
	m.state.Records["activation"] = candidate
	m.mu.Unlock()
	if err = m.save(); err != nil {
		t.Fatal(err)
	}
	if err = m.writeActivationJournal(journal); err != nil {
		t.Fatal(err)
	}
	return journal, destination
}

func TestRecoverInterruptedActivationRestoresPreviousPackageAndInventory(t *testing.T) {
	m, data, packages := activationFixture(t)
	installActivation(t, m, "1.0.0")
	journal, candidatePath := simulateActivationCrash(t, m, packages, false, true)
	if err := os.WriteFile(data, []byte("candidate-schema"), 0600); err != nil {
		t.Fatal(err)
	}
	restarted, err := NewManager(m.root)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if host, err := restarted.Get("activation"); err == nil {
			_ = host.Close()
		}
	}()
	recoveredSnapshot := false
	restarted.RecoverSnapshot = func(_ context.Context, ref ActivationSnapshotRef, committed bool) error {
		if committed || ref.ID != journal.ID || ref.FromVersion != "1.0.0" || ref.ToVersion != "2.0.0" {
			t.Fatalf("unexpected recovery decision: %+v committed=%t", ref, committed)
		}
		recoveredSnapshot = true
		return os.WriteFile(data, []byte("original-world"), 0600)
	}
	if err = restarted.RecoverTransactions(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !recoveredSnapshot || restarted.List()[0].Version != "1.0.0" {
		t.Fatal("interrupted update did not restore previous activation")
	}
	if _, err = os.Stat(candidatePath); !os.IsNotExist(err) {
		t.Fatal("interrupted candidate package was not removed")
	}
	world, err := os.ReadFile(data)
	if err != nil || string(world) != "original-world" {
		t.Fatalf("plugin data was not rolled back: %q %v", world, err)
	}
	host, err := restarted.Get("activation")
	if err != nil || !host.Available() {
		t.Fatal("previous plugin was not restarted after recovery")
	}
	if _, err = os.Stat(filepath.Join(m.root, "transactions", journal.ID+".json")); !os.IsNotExist(err) {
		t.Fatal("recovered activation journal was not removed")
	}
}

func TestRecoverCompletedActivationKeepsNewAndPreviousPackages(t *testing.T) {
	m, _, packages := activationFixture(t)
	installActivation(t, m, "1.0.0")
	journal, candidatePath := simulateActivationCrash(t, m, packages, true, true)
	restarted, err := NewManager(m.root)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if host, err := restarted.Get("activation"); err == nil {
			_ = host.Close()
		}
	}()
	finalized := false
	restarted.RecoverSnapshot = func(_ context.Context, ref ActivationSnapshotRef, committed bool) error {
		if !committed || ref.ID != journal.ID {
			t.Fatalf("completed transaction was rolled back: %+v committed=%t", ref, committed)
		}
		finalized = true
		return nil
	}
	if err = restarted.RecoverTransactions(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !finalized || restarted.List()[0].Version != "2.0.0" {
		t.Fatal("completed package activation was not retained")
	}
	if _, err = os.Stat(candidatePath); err != nil {
		t.Fatal("completed candidate package was removed")
	}
	if _, err = os.Stat(filepath.Join(m.root, "packages", "activation", "1.0.0")); err != nil {
		t.Fatal("previous usable package was not retained")
	}
	if _, err = os.Stat(filepath.Join(m.root, "transactions", journal.ID+".json")); !os.IsNotExist(err) {
		t.Fatal("completed activation journal was not finalized")
	}
	host, err := restarted.Get("activation")
	if err != nil {
		t.Fatal("completed plugin host missing")
	}
	var ack any
	if err = host.Call(context.Background(), "handshake", map[string]any{"protocolMajor": 1}, &ack); err != nil || !host.Available() {
		t.Fatal("completed plugin was not restarted")
	}
}
