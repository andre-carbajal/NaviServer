package runner

import (
	"context"
	"encoding/json"
	sdk "github.com/andre-carbajal/NaviServer/plugin-sdk"
	"naviserver/internal/domain"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestEndpointReservationsProtocolRangeAndRelease(t *testing.T) {
	s := &Supervisor{}
	release, err := s.reserveEndpoints("java", []sdk.Endpoint{{Name: "range", Protocol: "tcp", Port: 20000, PortEnd: 20010}})
	if err != nil {
		t.Fatal(err)
	}
	udp, err := s.reserveEndpoints("bedrock", []sdk.Endpoint{{Protocol: "udp", Port: 20000}})
	if err != nil {
		t.Fatal(err)
	}
	defer udp()
	if _, err = s.reserveEndpoints("overlap", []sdk.Endpoint{{Protocol: "tcp", Port: 19999, PortEnd: 20000}}); err == nil {
		t.Fatal("overlapping range allowed")
	}
	if len(s.endpointReservations) != 2 {
		t.Fatal("failed reservation changed peers")
	}
	release()
	next, err := s.reserveEndpoints("replacement", []sdk.Endpoint{{Protocol: "tcp", Port: 20005}})
	if err != nil {
		t.Fatal(err)
	}
	next()
}
func updateFixtureScript(t *testing.T, path string, transform func(string) string) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, []byte(transform(string(raw))), 0700); err != nil {
		t.Fatal(err)
	}
}
func TestPluginReadinessRegexpTransitionsAndLateReadyCannotOverrideStop(t *testing.T) {
	s, h := pluginSupervisorFixture(t)
	updateFixtureScript(t, filepath.Join(h.Directory, h.Manifest.EntryPoint), func(script string) string {
		script = strings.Replace(script, `game="import sys,os; print`, `game="import sys,os,time; time.sleep(.15); print`, 1)
		return strings.Replace(script, `"endpoints":[],"stop"`, `"endpoints":[],"readyPattern":"ready:[0-9]+","stop"`, 1)
	})
	if err := s.StartServer("one"); err != nil {
		t.Fatal(err)
	}
	record, _ := s.Store.GetServerByID("one")
	if record.Status != "STARTING" {
		t.Fatal(record.Status)
	}
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		record, _ = s.Store.GetServerByID("one")
		if record.Status == "RUNNING" {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if record.Status != "RUNNING" {
		t.Fatal(record.Status)
	}
	if err := s.StartServer("two"); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	s.processes["two"].stopRequested = true
	_ = s.Store.UpdateStatus("two", "STOPPING")
	s.mu.Unlock()
	time.Sleep(250 * time.Millisecond)
	record, _ = s.Store.GetServerByID("two")
	if record.Status != "STOPPING" {
		t.Fatal("late ready replaced stop", record.Status)
	}
}
func TestPluginMetricsMissingPlayersVersusObservedZero(t *testing.T) {
	s, h := pluginSupervisorFixture(t)
	updateFixtureScript(t, filepath.Join(h.Directory, h.Manifest.EntryPoint), func(script string) string {
		return strings.Replace(script, `elif method=="pid":`, `elif method=="metrics": result={"additional":{"ticks":0}, **({"players":{"online":0,"max":10,"players":[]}} if params["serverId"]=="two" else {})}
    elif method=="pid":`, 1)
	})
	var ack sdk.Manifest
	if err := h.Call(context.Background(), "handshake", nil, &ack); err != nil {
		t.Fatal(err)
	}
	one, _ := s.Store.GetServerByID("one")
	two, _ := s.Store.GetServerByID("two")
	absent := &domain.ServerStats{}
	zero := &domain.ServerStats{}
	s.pluginMetrics(one, absent)
	s.pluginMetrics(two, zero)
	if absent.PlayerObservation != nil || zero.PlayerObservation == nil || zero.PlayerObservation.Online != 0 || zero.Additional["ticks"] != float64(0) {
		t.Fatalf("absent=%+v zero=%+v", absent, zero)
	}
	raw, _ := json.Marshal(zero)
	if !strings.Contains(string(raw), "playerObservation") {
		t.Fatal(string(raw))
	}
}
