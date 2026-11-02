package server

import (
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"

	sdk "github.com/andre-carbajal/NaviServer/plugin-sdk"
	"naviserver/internal/domain"
	"naviserver/internal/storage"
)

// PortAllocator serializes core-owned allocations for one database. Leases
// cover provisioning/configuration writes until the assigned endpoints are
// durable in SQLite; stopped servers keep their endpoints reserved too.
type PortAllocator struct {
	store  *storage.GormStore
	mu     sync.Mutex
	leases map[uint64][]sdk.Endpoint
	nextID uint64
}

var portAllocators sync.Map // map[*storage.GormStore]*PortAllocator

func PortAllocatorFor(store *storage.GormStore) *PortAllocator {
	if store == nil {
		return &PortAllocator{}
	}
	if allocator, ok := portAllocators.Load(store); ok {
		return allocator.(*PortAllocator)
	}
	allocator, _ := portAllocators.LoadOrStore(store, &PortAllocator{store: store, leases: map[uint64][]sdk.Endpoint{}})
	return allocator.(*PortAllocator)
}

// Prepare applies declared endpoint mappings and reserves the resulting set.
// Values mapped by ConfigKey are always core-owned. On edits, matching old
// endpoints are retained; changed counts/conditions are allocated again.
func (a *PortAllocator) Prepare(
	typ sdk.ServerType,
	configuration map[string]any,
	oldEndpoints []sdk.Endpoint,
	excludeServerID string,
) (map[string]any, []sdk.Endpoint, int, func(), error) {
	if a == nil || a.store == nil {
		return nil, nil, 0, nil, fmt.Errorf("port allocator unavailable")
	}
	if err := sdk.ValidatePortAllocations(typ); err != nil {
		return nil, nil, 0, nil, err
	}
	config := cloneConfiguration(configuration)
	active := make([]sdk.PortAllocation, 0, len(typ.PortAllocations))
	for _, allocation := range typ.PortAllocations {
		if allocationActive(allocation, config) {
			active = append(active, allocation)
		}
	}
	if len(typ.PortAllocations) == 0 && typ.PortAllocations == nil && len(active) == 0 {
		return config, nil, 0, func() {}, nil
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	blocked, err := a.blockedEndpoints(excludeServerID)
	if err != nil {
		return nil, nil, 0, nil, err
	}
	for _, endpoints := range a.leases {
		blocked = append(blocked, endpoints...)
	}
	start, end, err := a.store.GetPortRange()
	if err != nil {
		return nil, nil, 0, nil, fmt.Errorf("get configured port range: %w", err)
	}
	if start < 1 || end > 65535 || start > end {
		return nil, nil, 0, nil, fmt.Errorf("invalid configured port range %d-%d; expected 1..65535", start, end)
	}

	// Fixed endpoints are reserved first so dynamic allocations cannot consume
	// a protocol-mandated port declared by the same server type.
	endpoints := make([]sdk.Endpoint, 0, len(active))
	for _, allocation := range active {
		if allocation.ConfigKey != "" {
			continue
		}
		host, err := allocationHost(allocation, config)
		if err != nil {
			return nil, nil, 0, nil, err
		}
		endpoint := sdk.Endpoint{Name: allocation.Name, Protocol: allocation.Protocol, Host: host, Port: allocation.Port}
		if err := a.checkEndpoint(endpoint, append(blocked, endpoints...)); err != nil {
			return nil, nil, 0, nil, err
		}
		endpoints = append(endpoints, endpoint)
	}

	for _, allocation := range active {
		if allocation.ConfigKey == "" {
			continue
		}
		count, err := allocationCount(allocation, config)
		if err != nil {
			return nil, nil, 0, nil, err
		}
		host, err := allocationHost(allocation, config)
		if err != nil {
			return nil, nil, 0, nil, err
		}
		var endpoint sdk.Endpoint
		if old := oldEndpoint(oldEndpoints, allocation.Name, allocation.Protocol, host, count); old != nil {
			if err := a.checkEndpoint(*old, append(blocked, endpoints...)); err == nil {
				endpoint = *old
			} else if probeErr := probeEndpoint(*old); probeErr != nil {
				return nil, nil, 0, nil, fmt.Errorf("previously allocated endpoint %s is no longer available: %w", old.Name, probeErr)
			}
		}
		if endpoint.Port == 0 {
			port, err := a.firstFreePort(start, end, count, allocation.Protocol, host, append(blocked, endpoints...))
			if err != nil {
				return nil, nil, 0, nil, err
			}
			endpoint = sdk.Endpoint{Name: allocation.Name, Protocol: allocation.Protocol, Host: host, Port: port}
			if count > 1 {
				endpoint.PortEnd = port + count - 1
			}
		}
		if err := setAllocatedValue(config, typ.Configuration.Properties[allocation.ConfigKey], allocation.ConfigKey, endpoint.Port, count); err != nil {
			return nil, nil, 0, nil, err
		}
		endpoints = append(endpoints, endpoint)
	}

	primary := 0
	primaryCount := 0
	for _, allocation := range active {
		if !allocation.Primary {
			continue
		}
		for _, endpoint := range endpoints {
			if endpoint.Name == allocation.Name {
				primary = endpoint.Port
				primaryCount++
				break
			}
		}
	}
	if len(endpoints) > 0 && primaryCount > 1 {
		return nil, nil, 0, nil, fmt.Errorf("server type %q declares multiple primary endpoints", typ.ID)
	}
	if len(endpoints) > 0 && primaryCount == 0 {
		primary = endpoints[0].Port
	}

	if len(endpoints) == 0 {
		return config, endpoints, primary, func() {}, nil
	}
	a.nextID++
	id := a.nextID
	a.leases[id] = append([]sdk.Endpoint(nil), endpoints...)
	var once sync.Once
	release := func() {
		once.Do(func() {
			a.mu.Lock()
			delete(a.leases, id)
			a.mu.Unlock()
		})
	}
	return config, endpoints, primary, release, nil
}

// ReserveTCPPort is retained for legacy creation flows.
func (a *PortAllocator) ReserveTCPPort(excludeServerID string) (int, func(), error) {
	if a == nil || a.store == nil {
		return 0, nil, fmt.Errorf("port allocator unavailable")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	start, end, err := a.store.GetPortRange()
	if err != nil {
		return 0, nil, err
	}
	if start < 1 || end > 65535 || start > end {
		return 0, nil, fmt.Errorf("invalid configured port range %d-%d; expected 1..65535", start, end)
	}
	blocked, err := a.blockedEndpoints(excludeServerID)
	if err != nil {
		return 0, nil, err
	}
	for _, endpoints := range a.leases {
		blocked = append(blocked, endpoints...)
	}
	port, err := a.firstFreePort(start, end, 1, "tcp", "", blocked)
	if err != nil {
		return 0, nil, err
	}
	a.nextID++
	id := a.nextID
	a.leases[id] = []sdk.Endpoint{{Name: "legacy", Protocol: "tcp", Port: port}}
	var once sync.Once
	release := func() { once.Do(func() { a.mu.Lock(); delete(a.leases, id); a.mu.Unlock() }) }
	return port, release, nil
}

func (a *PortAllocator) blockedEndpoints(excludeID string) ([]sdk.Endpoint, error) {
	servers, err := a.store.ListServers()
	if err != nil {
		return nil, err
	}
	var blocked []sdk.Endpoint
	for _, srv := range servers {
		if srv.ID == excludeID {
			continue
		}
		blocked = append(blocked, persistedEndpoints(srv)...)
	}
	return blocked, nil
}

func persistedEndpoints(srv domain.Server) []sdk.Endpoint {
	if len(srv.Endpoints) != 0 {
		return srv.Endpoints
	}
	if srv.Port > 0 {
		return []sdk.Endpoint{{Name: "legacy", Protocol: "tcp", Port: srv.Port}}
	}
	return nil
}

func (a *PortAllocator) firstFreePort(start, end, count int, protocol, host string, blocked []sdk.Endpoint) (int, error) {
	for port := start; port+count-1 <= end; port++ {
		candidate := sdk.Endpoint{Name: "allocation", Protocol: protocol, Host: host, Port: port}
		if count > 1 {
			candidate.PortEnd = port + count - 1
		}
		if a.checkEndpoint(candidate, blocked) == nil {
			return port, nil
		}
	}
	return 0, fmt.Errorf("no free %s allocation of %d port(s) in range %d-%d", protocol, count, start, end)
}

func (a *PortAllocator) checkEndpoint(endpoint sdk.Endpoint, blocked []sdk.Endpoint) error {
	end := endpoint.PortEnd
	if end == 0 {
		end = endpoint.Port
	}
	if endpoint.Port < 1 || end < endpoint.Port || end > 65535 || (endpoint.Protocol != "tcp" && endpoint.Protocol != "udp") {
		return fmt.Errorf("invalid endpoint %s", endpoint.Name)
	}
	for _, prior := range blocked {
		if sdk.EndpointsOverlap(endpoint, prior) {
			return fmt.Errorf("endpoint %s overlaps reserved endpoint %s", endpoint.Name, prior.Name)
		}
	}
	return probeEndpoint(endpoint)
}

func probeEndpoint(endpoint sdk.Endpoint) error {
	end := endpoint.PortEnd
	if end == 0 {
		end = endpoint.Port
	}
	for port := endpoint.Port; port <= end; port++ {
		address := net.JoinHostPort(endpoint.Host, strconv.Itoa(port))
		if endpoint.Protocol == "tcp" {
			listener, err := net.Listen("tcp", address)
			if err != nil {
				return err
			}
			_ = listener.Close()
		} else {
			listener, err := net.ListenPacket("udp", address)
			if err != nil {
				return err
			}
			_ = listener.Close()
		}
	}
	return nil
}

func cloneConfiguration(configuration map[string]any) map[string]any {
	copy := make(map[string]any, len(configuration))
	for key, value := range configuration {
		copy[key] = value
	}
	return copy
}

func allocationActive(allocation sdk.PortAllocation, config map[string]any) bool {
	for key, expected := range allocation.When {
		if !sameConfigValue(config[key], expected) {
			return false
		}
	}
	return true
}

func sameConfigValue(left, right any) bool {
	switch a := left.(type) {
	case int:
		switch b := right.(type) {
		case int:
			return a == b
		case float64:
			return float64(a) == b
		}
	case float64:
		switch b := right.(type) {
		case int:
			return a == float64(b)
		case float64:
			return a == b
		}
	}
	return fmt.Sprint(left) == fmt.Sprint(right)
}

func allocationCount(allocation sdk.PortAllocation, config map[string]any) (int, error) {
	count := allocation.Count
	if allocation.CountConfigKey != "" {
		switch value := config[allocation.CountConfigKey].(type) {
		case int:
			count = value
		case float64:
			if value != float64(int(value)) {
				return 0, fmt.Errorf("port allocation count %s must be an integer", allocation.CountConfigKey)
			}
			count = int(value)
		default:
			return 0, fmt.Errorf("port allocation count %s must be an integer", allocation.CountConfigKey)
		}
	}
	if count == 0 {
		count = 1
	}
	if count < 1 || count > 65535 {
		return 0, fmt.Errorf("port allocation count must be 1..65535")
	}
	return count, nil
}

func allocationHost(allocation sdk.PortAllocation, config map[string]any) (string, error) {
	if allocation.HostConfigKey == "" {
		return allocation.Host, nil
	}
	host, ok := config[allocation.HostConfigKey].(string)
	if !ok {
		return "", fmt.Errorf("port allocation host %s must be a string", allocation.HostConfigKey)
	}
	return host, nil
}

func oldEndpoint(endpoints []sdk.Endpoint, name, protocol, host string, count int) *sdk.Endpoint {
	for _, endpoint := range endpoints {
		if endpoint.Name != name || endpoint.Protocol != protocol || endpoint.Host != host {
			continue
		}
		end := endpoint.PortEnd
		if end == 0 {
			end = endpoint.Port
		}
		if end-endpoint.Port+1 == count {
			copy := endpoint
			return &copy
		}
	}
	return nil
}

func setAllocatedValue(configuration map[string]any, property sdk.Schema, key string, start, count int) error {
	if property.Type == "integer" {
		if count != 1 {
			return fmt.Errorf("integer port config %s cannot represent a range", key)
		}
		configuration[key] = start
		return nil
	}
	if property.Type != "string" {
		return fmt.Errorf("port config %s must be an integer or string", key)
	}
	if count == 1 {
		configuration[key] = strconv.Itoa(start)
	} else {
		configuration[key] = fmt.Sprintf("%d-%d", start, start+count-1)
	}
	return nil
}

// ParseLocalPortRange decodes an allocated integer or the contiguous string
// range used by plugin configuration fields.
func ParseLocalPortRange(value any) (int, int, error) {
	text, ok := value.(string)
	if !ok {
		if port, isInt := value.(int); isInt {
			return port, port, nil
		}
		if port, isNumber := value.(float64); isNumber && port == float64(int(port)) {
			return int(port), int(port), nil
		}
		return 0, 0, fmt.Errorf("port allocation is not an integer or range")
	}
	parts := strings.Split(text, "-")
	if len(parts) > 2 {
		return 0, 0, fmt.Errorf("invalid port allocation range")
	}
	start, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0, 0, err
	}
	end := start
	if len(parts) == 2 {
		end, err = strconv.Atoi(parts[1])
		if err != nil {
			return 0, 0, err
		}
	}
	if start < 1 || end < start || end > 65535 {
		return 0, 0, fmt.Errorf("invalid port allocation range %d-%d", start, end)
	}
	return start, end, nil
}
