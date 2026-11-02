package server

import (
	"encoding/json"
	"fmt"
	"net"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	sdk "github.com/andre-carbajal/NaviServer/plugin-sdk"
	"naviserver/internal/domain"
	"naviserver/internal/storage"
)

func newPortAllocatorFixture(t *testing.T, start, end int) (*storage.GormStore, *PortAllocator) {
	t.Helper()
	store, err := storage.NewGormStore(filepath.Join(t.TempDir(), "ports.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.SetPortRange(start, end); err != nil {
		t.Fatal(err)
	}
	return store, PortAllocatorFor(store)
}

func TestPortAllocatorSerializesConcurrentLeases(t *testing.T) {
	_, allocator := newPortAllocatorFixture(t, 45100, 45101)
	typ := sdk.ServerType{
		ID: "concurrent", Configuration: sdk.Schema{Type: "object", Properties: map[string]sdk.Schema{"port": {Type: "integer"}}},
		PortAllocations: []sdk.PortAllocation{{Name: "game", Protocol: "tcp", ConfigKey: "port", Primary: true}},
	}
	type result struct {
		port    int
		release func()
		err     error
	}
	start := make(chan struct{})
	results := make(chan result, 2)
	var wait sync.WaitGroup
	for i := 0; i < 2; i++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			<-start
			configuration, _, _, release, err := allocator.Prepare(typ, map[string]any{}, nil, "")
			port, _ := configuration["port"].(int)
			results <- result{port: port, release: release, err: err}
		}()
	}
	close(start)
	wait.Wait()
	close(results)
	seen := map[int]bool{}
	var releases []func()
	for item := range results {
		if item.err != nil {
			t.Fatal(item.err)
		}
		if seen[item.port] {
			t.Fatalf("concurrent requests leased port %d twice", item.port)
		}
		seen[item.port] = true
		releases = append(releases, item.release)
	}
	for _, release := range releases {
		release()
	}
}

func TestPortAllocatorCanSupplyRequiredMappedConfigKey(t *testing.T) {
	_, allocator := newPortAllocatorFixture(t, 45110, 45111)
	typ := sdk.ServerType{
		ID: "required-port", Configuration: sdk.Schema{Type: "object", Required: []string{"port"}, Properties: map[string]sdk.Schema{"port": {Type: "integer"}}},
		PortAllocations: []sdk.PortAllocation{{Name: "game", Protocol: "tcp", ConfigKey: "port", Primary: true}},
	}
	configuration, _, _, release, err := allocator.Prepare(typ, map[string]any{}, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if err := sdk.ValidateConfiguration(typ.Configuration, configuration); err != nil {
		t.Fatalf("core-assigned required config key did not validate: %v (config=%v)", err, configuration)
	}
}

func TestPortAllocatorReservesStoppedServers(t *testing.T) {
	store, allocator := newPortAllocatorFixture(t, 45200, 45201)
	if err := store.SaveServer(&domain.Server{
		ID: "stopped", Name: "Stopped", Status: "STOPPED", Port: 45200,
		Endpoints: []sdk.Endpoint{{Name: "old", Protocol: "tcp", Port: 45200}}, CreatedAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	typ := sdk.ServerType{ID: "game", Configuration: sdk.Schema{Type: "object", Properties: map[string]sdk.Schema{"port": {Type: "integer"}}}, PortAllocations: []sdk.PortAllocation{{Name: "game", Protocol: "tcp", ConfigKey: "port"}}}
	configuration, endpoints, _, release, err := allocator.Prepare(typ, nil, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if configuration["port"] != 45201 || len(endpoints) != 1 || endpoints[0].Port != 45201 {
		t.Fatalf("stopped endpoint was not reserved: config=%v endpoints=%+v", configuration, endpoints)
	}
}

func TestPortAllocatorSeparatesTCPAndUDPSpaces(t *testing.T) {
	_, allocator := newPortAllocatorFixture(t, 45300, 45300)
	typ := sdk.ServerType{
		ID: "duplex", Configuration: sdk.Schema{Type: "object", Properties: map[string]sdk.Schema{"tcpPort": {Type: "integer"}, "udpPort": {Type: "integer"}}},
		PortAllocations: []sdk.PortAllocation{
			{Name: "signal", Protocol: "tcp", ConfigKey: "tcpPort"},
			{Name: "gameplay", Protocol: "udp", ConfigKey: "udpPort"},
		},
	}
	configuration, endpoints, _, release, err := allocator.Prepare(typ, nil, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if configuration["tcpPort"] != 45300 || configuration["udpPort"] != 45300 || len(endpoints) != 2 {
		t.Fatalf("TCP/UDP numeric port reuse was not allowed: config=%v endpoints=%+v", configuration, endpoints)
	}
}

func TestPortAllocatorWritesStringRangeAndReusesSavedAssignment(t *testing.T) {
	store, allocator := newPortAllocatorFixture(t, 45400, 45404)
	typ := sdk.ServerType{
		ID: "range", Configuration: sdk.Schema{Type: "object", Properties: map[string]sdk.Schema{"udpPorts": {Type: "string"}, "count": {Type: "integer"}}},
		PortAllocations: []sdk.PortAllocation{{Name: "gameplay", Protocol: "udp", ConfigKey: "udpPorts", CountConfigKey: "count", Primary: true}},
	}
	configuration, endpoints, primaryPort, release, err := allocator.Prepare(typ, map[string]any{"udpPorts": "1-2", "count": 3}, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if configuration["udpPorts"] != "45400-45402" || len(endpoints) != 1 || endpoints[0].Port != 45400 || endpoints[0].PortEnd != 45402 || primaryPort != 45400 {
		release()
		t.Fatalf("allocated range was not mapped to config: config=%v endpoints=%+v primary=%d", configuration, endpoints, primaryPort)
	}
	encoded, err := json.Marshal(configuration)
	if err != nil {
		release()
		t.Fatal(err)
	}
	if err := store.SaveServer(&domain.Server{ID: "saved", Name: "Saved", Status: "STOPPED", Port: primaryPort, Endpoints: endpoints, Configuration: encoded, CreatedAt: time.Now()}); err != nil {
		release()
		t.Fatal(err)
	}
	release()

	configuration, endpoints, primaryPort, release, err = allocator.Prepare(typ, map[string]any{"udpPorts": "manual", "count": 3}, endpoints, "saved")
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if configuration["udpPorts"] != "45400-45402" || endpoints[0].Port != 45400 || endpoints[0].PortEnd != 45402 || primaryPort != 45400 {
		t.Fatalf("saved assignment changed during config update: config=%v endpoints=%+v primary=%d", configuration, endpoints, primaryPort)
	}
}

func TestPortAllocatorDoesNotSilentlyMoveAnUnavailableSavedEndpoint(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	port := listener.Addr().(*net.TCPAddr).Port
	store, allocator := newPortAllocatorFixture(t, port, port+1)
	oldEndpoints := []sdk.Endpoint{{Name: "game", Protocol: "tcp", Port: port}}
	if err := store.SaveServer(&domain.Server{ID: "existing", Name: "Existing", Status: "STOPPED", Port: port, Endpoints: oldEndpoints, CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	typ := sdk.ServerType{ID: "game", Configuration: sdk.Schema{Type: "object", Properties: map[string]sdk.Schema{"port": {Type: "integer"}}}, PortAllocations: []sdk.PortAllocation{{Name: "game", Protocol: "tcp", ConfigKey: "port"}}}
	_, _, _, release, err := allocator.Prepare(typ, nil, oldEndpoints, "existing")
	if err == nil {
		if release != nil {
			release()
		}
		t.Fatal("allocator silently moved a saved endpoint after its OS bind probe failed")
	}
	if !strings.Contains(err.Error(), "previously allocated endpoint") {
		t.Fatalf("unexpected error for occupied saved endpoint: %v", err)
	}
}

func TestPortAllocatorRejectsOversizedRangeCount(t *testing.T) {
	_, allocator := newPortAllocatorFixture(t, 45500, 45502)
	typ := sdk.ServerType{
		ID: "too-wide", Configuration: sdk.Schema{Type: "object", Properties: map[string]sdk.Schema{"ports": {Type: "string"}, "count": {Type: "integer"}}},
		PortAllocations: []sdk.PortAllocation{{Name: "gameplay", Protocol: "udp", ConfigKey: "ports", CountConfigKey: "count"}},
	}
	_, _, _, release, err := allocator.Prepare(typ, map[string]any{"count": 5}, nil, "")
	if err == nil {
		if release != nil {
			release()
		}
		t.Fatal("range request larger than configured pool was accepted")
	}
	if !strings.Contains(err.Error(), "no free udp allocation") {
		t.Fatalf("unexpected allocation error: %v", err)
	}
}

func TestPortRangeLimitValidation(t *testing.T) {
	store, _ := newPortAllocatorFixture(t, 45600, 45601)
	for _, ports := range [][2]int{{0, 10}, {1, 65536}, {10, 9}} {
		if err := store.SetPortRange(ports[0], ports[1]); err == nil {
			t.Fatalf("accepted invalid port range %s", fmt.Sprint(ports))
		}
	}
}
