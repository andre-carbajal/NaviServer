package loader

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

type loaderRoundTripper func(*http.Request) (*http.Response, error)

func (roundTrip loaderRoundTripper) RoundTrip(request *http.Request) (*http.Response, error) {
	return roundTrip(request)
}

func useLoaderHTTPFixture(t *testing.T, roundTrip loaderRoundTripper) {
	t.Helper()
	previous := http.DefaultTransport
	http.DefaultTransport = roundTrip
	t.Cleanup(func() { http.DefaultTransport = previous })
}

func loaderJSONResponse(request *http.Request, body string) *http.Response {
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    request,
	}
}

func TestFabricProviderMetadataUsesItsVersionEndpoints(t *testing.T) {
	useLoaderHTTPFixture(t, func(request *http.Request) (*http.Response, error) {
		switch request.URL.String() {
		case FabricAPIURL + "game":
			return loaderJSONResponse(request, `[{"version":"1.21.10","stable":true},{"version":"1.21.11-rc1","stable":false}]`), nil
		case FabricAPIURL + "loader":
			return loaderJSONResponse(request, `[{"version":"0.16.10"},{"version":"0.17.0-beta"}]`), nil
		default:
			return nil, fmt.Errorf("unexpected Fabric request: %s", request.URL)
		}
	})

	metadata, err := (&FabricLoader{Context: context.Background()}).GetMetadata(LoaderOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if metadata.LatestVersion != "1.21.10" || strings.Join(metadata.MinecraftVersions, ",") != "1.21.10" {
		t.Fatalf("Fabric game versions mismatch: %+v", metadata)
	}
	if strings.Join(metadata.LoaderVersions, ",") != "0.16.10,0.17.0-beta" {
		t.Fatalf("Fabric loader versions mismatch: %+v", metadata.LoaderVersions)
	}
}

func TestForgeProviderMetadataUsesOfficialPromotionsAndMavenMetadata(t *testing.T) {
	useLoaderHTTPFixture(t, func(request *http.Request) (*http.Response, error) {
		switch request.URL.String() {
		case ForgePromotionsURL:
			return loaderJSONResponse(request, `{"promos":{"1.21.9-latest":"59.1.0","1.21.10-latest":"60.0.2","1.21.10-recommended":"60.0.1"}}`), nil
		case ForgeMavenMetadataURL:
			return loaderJSONResponse(request, `<metadata><versioning><versions><version>1.21.10-60.0.1</version><version>1.21.10-60.0.2</version><version>1.21.9-59.1.0</version></versions></versioning></metadata>`), nil
		default:
			return nil, fmt.Errorf("unexpected Forge request: %s", request.URL)
		}
	})

	metadata, err := (&ForgeLoader{Context: context.Background()}).GetMetadata(LoaderOptions{MCVersion: "1.21.10"})
	if err != nil {
		t.Fatal(err)
	}
	if metadata.LatestVersion != "1.21.10" || strings.Join(metadata.MinecraftVersions, ",") != "1.21.10,1.21.9" {
		t.Fatalf("Forge game versions mismatch: %+v", metadata)
	}
	if strings.Join(metadata.LoaderVersions, ",") != "1.21.10-60.0.2,1.21.10-60.0.1" {
		t.Fatalf("Forge loader versions mismatch: %+v", metadata.LoaderVersions)
	}
}

func TestForgeLoadUsesCanonicalMavenVersionForFullAndShortSelections(t *testing.T) {
	for _, selected := range []string{"26.3-66.1.0", "66.1.0"} {
		t.Run(selected, func(t *testing.T) {
			const expectedURL = ForgeMavenURL + "26.3-66.1.0/forge-26.3-66.1.0-installer.jar"
			requestedURL := ""
			useLoaderHTTPFixture(t, func(request *http.Request) (*http.Response, error) {
				switch request.URL.String() {
				case ForgePromotionsURL:
					return loaderJSONResponse(request, `{"promos":{"26.3-latest":"66.1.0"}}`), nil
				case ForgeMavenMetadataURL:
					return loaderJSONResponse(request, `<metadata><versioning><versions><version>26.3-66.1.0</version></versions></versioning></metadata>`), nil
				case expectedURL:
					requestedURL = request.URL.String()
					return loaderJSONResponse(request, "installer"), nil
				default:
					return nil, fmt.Errorf("unexpected Forge request: %s", request.URL)
				}
			})

			_, err := (&ForgeLoader{Context: context.Background()}).Load(LoaderOptions{
				Context: context.Background(), MCVersion: "26.3", LoaderVersion: selected,
			}, t.TempDir(), nil)
			if err == nil || !strings.Contains(err.Error(), "absolute Java path is required") {
				t.Fatalf("expected fixture to stop before running the installer, got %v", err)
			}
			if requestedURL != expectedURL {
				t.Fatalf("Forge installer URL = %q, want %q", requestedURL, expectedURL)
			}
		})
	}
}

func TestForgeLoadRejectsUnadvertisedLoaderVersion(t *testing.T) {
	useLoaderHTTPFixture(t, func(request *http.Request) (*http.Response, error) {
		switch request.URL.String() {
		case ForgePromotionsURL:
			return loaderJSONResponse(request, `{"promos":{"26.3-latest":"66.1.0"}}`), nil
		case ForgeMavenMetadataURL:
			return loaderJSONResponse(request, `<metadata><versioning><versions><version>26.3-66.1.0</version></versions></versioning></metadata>`), nil
		default:
			return nil, fmt.Errorf("unadvertised Forge loader version attempted a download: %s", request.URL)
		}
	})

	_, err := (&ForgeLoader{Context: context.Background()}).Load(LoaderOptions{
		Context: context.Background(), MCVersion: "26.3", LoaderVersion: "66.9.9",
	}, t.TempDir(), nil)
	if err == nil || !strings.Contains(err.Error(), "invalid Forge loader version") {
		t.Fatalf("expected unadvertised Forge loader version to be rejected, got %v", err)
	}
}
