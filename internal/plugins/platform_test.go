package plugins

import (
	sdk "github.com/andre-carbajal/NaviServer/plugin-sdk"
	"runtime"
	"testing"
)

func TestNormalizeSystemVersion(t *testing.T) {
	for input, want := range map[string]string{
		"44":                                 "44.0.0",
		"01.002.0003":                        "1.2.3",
		"999999999999999999999999999999.2.3": "999999999999999999999999999999.2.3",
		"1..3":                               "",
		"v1.2":                               "",
		"1.2-preview":                        "",
	} {
		if got := normalizeSystemVersion(input); got != want {
			t.Errorf("normalizeSystemVersion(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestValidateHostPlatformChecksDistributionAndMinimumVersion(t *testing.T) {
	platform := sdk.Platform{OS: runtime.GOOS, Arch: runtime.GOARCH}
	if err := ValidateHostPlatform(sdk.Manifest{Platforms: []sdk.Platform{platform}}); err != nil {
		t.Fatalf("current host rejected: %v", err)
	}
	platform.Distribution = "unsupported-test-distro"
	if err := ValidateHostPlatform(sdk.Manifest{Platforms: []sdk.Platform{platform}}); err == nil {
		t.Fatal("unsupported distribution accepted")
	}
	platform.Distribution = ""
	platform.MinVersion = "999999999999999999999999999999.0.0"
	if err := ValidateHostPlatform(sdk.Manifest{Platforms: []sdk.Platform{platform}}); err == nil {
		t.Fatal("host below the minimum OS version accepted")
	}
}
