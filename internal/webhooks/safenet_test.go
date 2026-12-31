package webhooks

import (
	"context"
	"net"
	"testing"
)

type resolverFixture map[string][]string

func (r resolverFixture) LookupIPAddr(_ context.Context, host string) ([]net.IPAddr, error) {
	values := r[host]
	result := make([]net.IPAddr, 0, len(values))
	for _, value := range values {
		result = append(result, net.IPAddr{IP: net.ParseIP(value)})
	}
	return result, nil
}

func TestResolvePublicHostRejectsLocalAndReservedNetworks(t *testing.T) {
	for _, ip := range []string{"127.0.0.1", "10.1.2.3", "169.254.1.1", "100.64.0.1", "192.0.2.1", "198.18.0.1", "::1", "fd00::1", "fe80::1", "2001:db8::1"} {
		t.Run(ip, func(t *testing.T) {
			resolver := resolverFixture{"webhook.example": {ip}}
			if _, err := ResolvePublicHost(context.Background(), resolver, "webhook.example", true); err == nil {
				t.Fatalf("accepted non-public address %s", ip)
			}
		})
	}
	resolver := resolverFixture{"webhook.example": {"93.184.216.34"}}
	if _, err := ResolvePublicHost(context.Background(), resolver, "webhook.example", true); err != nil {
		t.Fatalf("rejected a public address: %v", err)
	}
	resolver["webhook.example"] = []string{"93.184.216.34", "127.0.0.1"}
	if _, err := ResolvePublicHost(context.Background(), resolver, "webhook.example", true); err == nil {
		t.Fatal("accepted a hostname with a mixed public/private DNS answer")
	}
}
