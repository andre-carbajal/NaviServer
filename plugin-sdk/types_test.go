package pluginsdk

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestPortAllocationNilAndEmptyRemainDistinctOnWire(t *testing.T) {
	legacy, err := json.Marshal(ServerType{ID: "legacy", Name: "Legacy"})
	if err != nil || !strings.Contains(string(legacy), `"portAllocations":null`) {
		t.Fatalf("nil legacy declaration was not retained: %s %v", legacy, err)
	}
	intentionalEmpty, err := json.Marshal(ServerType{ID: "networkless", Name: "Networkless", PortAllocations: []PortAllocation{}})
	if err != nil || !strings.Contains(string(intentionalEmpty), `"portAllocations":[]`) {
		t.Fatalf("explicit empty declaration was not retained: %s %v", intentionalEmpty, err)
	}
	var decoded ServerType
	if err := json.Unmarshal(legacy, &decoded); err != nil || decoded.PortAllocations != nil {
		t.Fatalf("legacy declaration did not decode as nil: %#v %v", decoded.PortAllocations, err)
	}
	if err := json.Unmarshal(intentionalEmpty, &decoded); err != nil || decoded.PortAllocations == nil {
		t.Fatalf("explicit empty declaration did not remain non-nil: %#v %v", decoded.PortAllocations, err)
	}
}

func TestEndpointsOverlapRespectsProtocolRangeAndHost(t *testing.T) {
	tests := []struct {
		name string
		a, b Endpoint
		want bool
	}{
		{"tcp and udp use separate port spaces", Endpoint{Protocol: "tcp", Port: 21000}, Endpoint{Protocol: "udp", Port: 21000}, false},
		{"overlapping ranges", Endpoint{Protocol: "tcp", Port: 21000, PortEnd: 21010}, Endpoint{Protocol: "tcp", Port: 21010}, true},
		{"disjoint ranges", Endpoint{Protocol: "tcp", Port: 21000, PortEnd: 21010}, Endpoint{Protocol: "tcp", Port: 21011}, false},
		{"wildcard overlaps literal IPv4", Endpoint{Protocol: "udp", Host: "0.0.0.0", Port: 21000}, Endpoint{Protocol: "udp", Host: "192.0.2.10", Port: 21000}, true},
		{"distinct literal IPv4 addresses", Endpoint{Protocol: "udp", Host: "192.0.2.10", Port: 21000}, Endpoint{Protocol: "udp", Host: "192.0.2.11", Port: 21000}, false},
		{"specific IPv6 and IPv4 are disjoint", Endpoint{Protocol: "udp", Host: "2001:db8::1", Port: 21000}, Endpoint{Protocol: "udp", Host: "192.0.2.10", Port: 21000}, false},
		{"unspecified IPv6 may be dual-stack", Endpoint{Protocol: "tcp", Host: "::", Port: 21000}, Endpoint{Protocol: "tcp", Host: "192.0.2.10", Port: 21000}, true},
		{"specific loopback families are disjoint", Endpoint{Protocol: "tcp", Host: "::1", Port: 21000}, Endpoint{Protocol: "tcp", Host: "127.0.0.1", Port: 21000}, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := EndpointsOverlap(test.a, test.b); got != test.want {
				t.Fatalf("EndpointsOverlap(%+v, %+v) = %v, want %v", test.a, test.b, got, test.want)
			}
		})
	}
}
