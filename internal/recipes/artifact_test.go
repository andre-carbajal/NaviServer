package recipes

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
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

type roundTripFixture func(*http.Request) (*http.Response, error)

func (f roundTripFixture) RoundTrip(request *http.Request) (*http.Response, error) { return f(request) }

func TestResolvePublicRejectsLocalAndReservedNetworks(t *testing.T) {
	for _, ip := range []string{"127.0.0.1", "10.1.2.3", "169.254.1.1", "100.64.0.1", "192.0.2.1", "198.18.0.1", "::1", "fd00::1", "fe80::1", "2001:db8::1"} {
		t.Run(ip, func(t *testing.T) {
			resolver := resolverFixture{"artifact.example": {ip}}
			u, _ := url.Parse("https://artifact.example/server.zip")
			if _, err := resolvePublic(context.Background(), resolver, u); err == nil {
				t.Fatalf("accepted non-public address %s", ip)
			}
		})
	}
	resolver := resolverFixture{"artifact.example": {"93.184.216.34"}}
	u, _ := url.Parse("https://artifact.example/server.zip")
	if _, err := resolvePublic(context.Background(), resolver, u); err != nil {
		t.Fatalf("rejected a public address: %v", err)
	}
	resolver["artifact.example"] = []string{"93.184.216.34", "127.0.0.1"}
	if _, err := resolvePublic(context.Background(), resolver, u); err == nil {
		t.Fatal("accepted a hostname with a mixed public/private DNS answer")
	}
}

func TestFetcherFollowsOnlyHTTPSPublicRedirectsAndChecksDigest(t *testing.T) {
	body := []byte("archive fixture")
	digest := sha256.Sum256(body)
	resolver := resolverFixture{
		"origin.example": {"93.184.216.34"},
		"cdn.example":    {"142.250.72.14"},
	}
	calls := 0
	progressRead, progressTotal := int64(0), int64(0)
	fetcher := Fetcher{Resolver: resolver, Progress: func(read, total int64) { progressRead, progressTotal = read, total }, Transport: roundTripFixture(func(request *http.Request) (*http.Response, error) {
		calls++
		if request.URL.Host == "origin.example" {
			return &http.Response{StatusCode: http.StatusFound, Header: http.Header{"Location": []string{"https://cdn.example/file.zip?signature=ephemeral"}}, Body: io.NopCloser(strings.NewReader(""))}, nil
		}
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(body)), ContentLength: int64(len(body))}, nil
	})}
	artifact := Artifact{URL: "https://origin.example/file.zip", SHA256: hex.EncodeToString(digest[:]), Format: "zip"}
	got, err := fetcher.Fetch(context.Background(), artifact)
	if err != nil || !bytes.Equal(got, body) || calls != 2 {
		t.Fatalf("fetch failed: %q calls=%d err=%v", got, calls, err)
	}
	if progressRead != int64(len(body)) || progressTotal != int64(len(body)) {
		t.Fatalf("download progress = %d/%d, want %d/%d", progressRead, progressTotal, len(body), len(body))
	}
	artifact.SHA256 = strings.Repeat("0", 64)
	if _, err := fetcher.Fetch(context.Background(), artifact); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("bad artifact checksum accepted: %v", err)
	}
}

func TestFetcherRejectsUnsafeRedirectAndOversizeResponse(t *testing.T) {
	resolver := resolverFixture{"origin.example": {"93.184.216.34"}, "private.example": {"127.0.0.1"}}
	for _, target := range []string{"http://origin.example/file.zip", "https://private.example/file.zip", "https://origin.example:8443/file.zip"} {
		t.Run(target, func(t *testing.T) {
			fetcher := Fetcher{Resolver: resolver, Transport: roundTripFixture(func(request *http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: http.StatusFound, Header: http.Header{"Location": []string{target}}, Body: io.NopCloser(strings.NewReader(""))}, nil
			})}
			artifact := Artifact{URL: "https://origin.example/file.zip", SHA256: strings.Repeat("0", 64), Format: "zip"}
			if _, err := fetcher.Fetch(context.Background(), artifact); err == nil {
				t.Fatal("unsafe redirect accepted")
			}
		})
	}
	fetcher := Fetcher{Resolver: resolver, Transport: roundTripFixture(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("")), ContentLength: MaxArtifactBytes + 1}, nil
	})}
	artifact := Artifact{URL: "https://origin.example/file.zip", SHA256: strings.Repeat("0", 64), Format: "zip"}
	if _, err := fetcher.Fetch(context.Background(), artifact); err == nil {
		t.Fatal("oversize content-length accepted")
	}
}

func TestFetcherAllowsAtMostFivePublicRedirects(t *testing.T) {
	body := []byte("archive")
	digest := sha256.Sum256(body)
	resolver := resolverFixture{"origin.example": {"93.184.216.34"}}
	for redirects := 5; redirects <= 6; redirects++ {
		name := map[int]string{5: "five", 6: "six"}[redirects]
		t.Run(name, func(t *testing.T) {
			calls := 0
			fetcher := Fetcher{Resolver: resolver, Transport: roundTripFixture(func(request *http.Request) (*http.Response, error) {
				calls++
				if calls <= redirects {
					return &http.Response{StatusCode: http.StatusFound, Header: http.Header{"Location": []string{request.URL.Path + "-next"}}, Body: io.NopCloser(strings.NewReader(""))}, nil
				}
				return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(body)), ContentLength: int64(len(body))}, nil
			})}
			artifact := Artifact{URL: "https://origin.example/file.zip", SHA256: hex.EncodeToString(digest[:]), Format: "zip"}
			_, err := fetcher.Fetch(context.Background(), artifact)
			if redirects == 5 && err != nil {
				t.Fatalf("five redirects should be allowed: %v", err)
			}
			if redirects == 6 && err == nil {
				t.Fatal("six redirects should be rejected")
			}
		})
	}
}
