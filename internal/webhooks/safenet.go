package webhooks

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

type IPResolver interface {
	LookupIPAddr(context.Context, string) ([]net.IPAddr, error)
}

// NewSafeTransport returns an HTTP transport that refuses connections to
// loopback, private, link-local, and reserved network addresses.
func NewSafeTransport(resolver IPResolver, allowIPLiteral bool) *http.Transport {
	if resolver == nil {
		resolver = net.DefaultResolver
	}
	dialer := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	return &http.Transport{
		Proxy:                 nil,
		TLSClientConfig:       &tls.Config{MinVersion: tls.VersionTLS12},
		DisableCompression:    true,
		MaxIdleConns:          10,
		IdleConnTimeout:       30 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(address)
			if err != nil {
				return nil, errors.New("invalid destination address")
			}
			ips, err := ResolvePublicHost(ctx, resolver, host, allowIPLiteral)
			if err != nil {
				return nil, err
			}
			var failures []error
			for _, ip := range ips {
				conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
				if err == nil {
					return conn, nil
				}
				failures = append(failures, err)
			}
			return nil, errors.Join(failures...)
		},
	}
}

// ValidateWebhookURL checks that rawURL is an http/https URL whose target host
// resolves solely to public IP addresses (blocking loopback, private, and link-local ranges).
func ValidateWebhookURL(ctx context.Context, resolver IPResolver, rawURL string) error {
	if resolver == nil {
		resolver = net.DefaultResolver
	}
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Hostname() == "" {
		return errors.New("url must be a valid http or https URL")
	}
	if u.User != nil {
		return errors.New("url must not contain credentials")
	}
	_, err = ResolvePublicHost(ctx, resolver, u.Hostname(), true)
	return err
}

// ResolvePublicHost validates host and verifies all resolved addresses are public.
func ResolvePublicHost(ctx context.Context, resolver IPResolver, host string, allowIPLiteral bool) ([]net.IPAddr, error) {
	if resolver == nil {
		resolver = net.DefaultResolver
	}
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	if host == "" || strings.Contains(host, "%") || host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
		return nil, errors.New("invalid destination hostname")
	}
	if ip := net.ParseIP(host); ip != nil {
		if !allowIPLiteral {
			return nil, errors.New("invalid destination hostname")
		}
		if !IsPublicAddress(ip) {
			return nil, errors.New("destination resolves to a non-public address")
		}
		return []net.IPAddr{{IP: ip}}, nil
	}
	addresses, err := resolver.LookupIPAddr(ctx, host)
	if err != nil || len(addresses) == 0 || len(addresses) > 32 {
		return nil, errors.New("destination hostname lookup failed")
	}
	for _, address := range addresses {
		if !IsPublicAddress(address.IP) {
			return nil, errors.New("destination hostname resolves to a non-public address")
		}
	}
	return addresses, nil
}

var blockedPrefixes = func() []netip.Prefix {
	ranges := []string{
		"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4",
		"64:ff9b::/96", "64:ff9b:1::/48", "2001::/23", "2001:db8::/32", "2002::/16", "3fff::/20",
	}
	prefixes := make([]netip.Prefix, 0, len(ranges))
	for _, value := range ranges {
		prefixes = append(prefixes, netip.MustParsePrefix(value))
	}
	return prefixes
}()

// IsPublicAddress reports whether ip is a publicly routable unicast address.
func IsPublicAddress(ip net.IP) bool {
	address, err := netip.ParseAddr(ip.String())
	if err != nil {
		return false
	}
	address = address.Unmap()
	if !address.IsGlobalUnicast() || address.IsPrivate() || address.IsLoopback() || address.IsLinkLocalUnicast() || address.IsMulticast() || address.IsUnspecified() {
		return false
	}
	for _, prefix := range blockedPrefixes {
		if prefix.Contains(address) {
			return false
		}
	}
	return true
}
