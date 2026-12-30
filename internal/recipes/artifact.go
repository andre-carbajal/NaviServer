package recipes

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

const MaxArtifactBytes int64 = 512 << 20

type IPResolver interface {
	LookupIPAddr(context.Context, string) ([]net.IPAddr, error)
}

type Fetcher struct {
	Resolver  IPResolver
	Transport http.RoundTripper
	Progress  func(downloaded, total int64)
}

func (f Fetcher) Fetch(ctx context.Context, artifact Artifact) ([]byte, error) {
	if err := validateArtifact(artifact); err != nil {
		return nil, err
	}
	resolver := f.Resolver
	if resolver == nil {
		resolver = net.DefaultResolver
	}
	u, _ := url.Parse(artifact.URL)
	if _, err := resolvePublic(ctx, resolver, u); err != nil {
		return nil, errors.New("artifact destination is not publicly reachable")
	}
	transport := f.Transport
	if transport == nil {
		transport = NewSafeTransport(resolver, false)
	}
	client := &http.Client{
		Transport: transport,
		Timeout:   5 * time.Minute,
		CheckRedirect: func(request *http.Request, via []*http.Request) error {
			if len(via) > 5 {
				return errors.New("too many artifact redirects")
			}
			if _, err := resolvePublic(request.Context(), resolver, request.URL); err != nil {
				return errors.New("artifact redirect destination is forbidden")
			}
			return nil
		},
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, artifact.URL, nil)
	if err != nil {
		return nil, errors.New("invalid artifact URL")
	}
	request.Header.Set("User-Agent", "NaviServer-recipe-engine")
	response, err := client.Do(request)
	if err != nil {
		return nil, errors.New("artifact download failed")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK || response.ContentLength > MaxArtifactBytes {
		return nil, errors.New("artifact response was rejected")
	}
	progress := &progressReader{reader: response.Body, total: response.ContentLength, callback: f.Progress, next: 4 << 20}
	data, err := io.ReadAll(io.LimitReader(progress, MaxArtifactBytes+1))
	if err != nil || int64(len(data)) > MaxArtifactBytes {
		return nil, errors.New("artifact exceeds the download limit")
	}
	actual := sha256.Sum256(data)
	expected, err := hex.DecodeString(artifact.SHA256)
	if err != nil {
		return nil, errors.New("invalid artifact digest")
	}
	if subtle.ConstantTimeCompare(actual[:], expected) != 1 {
		return nil, errors.New("artifact checksum mismatch")
	}
	return data, nil
}

type progressReader struct {
	reader   io.Reader
	callback func(downloaded, total int64)
	total    int64
	read     int64
	next     int64
}

func (r *progressReader) Read(buffer []byte) (int, error) {
	n, err := r.reader.Read(buffer)
	if n > 0 {
		r.read += int64(n)
	}
	if r.callback != nil && (r.read >= r.next || err == io.EOF) {
		r.callback(r.read, r.total)
		r.next = r.read + (4 << 20)
	}
	return n, err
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

func resolvePublic(ctx context.Context, resolver IPResolver, u *url.URL) ([]net.IPAddr, error) {
	if u == nil || u.Scheme != "https" || u.User != nil || u.Fragment != "" || u.Hostname() == "" {
		return nil, errors.New("only HTTPS destinations are allowed")
	}
	if u.Port() != "" && u.Port() != "443" {
		return nil, errors.New("nonstandard artifact ports are not allowed")
	}
	return ResolvePublicHost(ctx, resolver, u.Hostname(), false)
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
			return nil, errors.New("invalid artifact hostname")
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
