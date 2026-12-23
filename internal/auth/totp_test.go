package auth

import (
	"strings"
	"testing"
	"time"
)

func TestGenerateTOTPCodeRFC6238Vectors(t *testing.T) {
	// RFC 6238 SHA1 test secret: ASCII "12345678901234567890" -> Base32 "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	secret := "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	// RFC 6238 Table 1 SHA1 8-digit vectors truncated to last 6 digits:
	tests := []struct {
		unix int64
		want string
	}{
		{59, "287082"},
		{1111111109, "081804"},
		{1111111111, "050471"},
		{1234567890, "005924"},
		{2000000000, "279037"},
	}

	for _, tt := range tests {
		got, err := GenerateTOTPCode(secret, time.Unix(tt.unix, 0).UTC())
		if err != nil {
			t.Fatalf("GenerateTOTPCode(%d) error: %v", tt.unix, err)
		}
		if got != tt.want {
			t.Fatalf("GenerateTOTPCode(%d) = %q, want %q", tt.unix, got, tt.want)
		}
	}
}

func TestValidateTOTPCodeSkew(t *testing.T) {
	secret, err := GenerateTOTPSecret()
	if err != nil {
		t.Fatalf("GenerateTOTPSecret() error: %v", err)
	}

	now := time.Unix(1700000000, 0).UTC()
	codeNow, _ := GenerateTOTPCode(secret, now)
	codePrev, _ := GenerateTOTPCode(secret, now.Add(-30*time.Second))
	codeNext, _ := GenerateTOTPCode(secret, now.Add(30*time.Second))
	codeTooOld, _ := GenerateTOTPCode(secret, now.Add(-90*time.Second))

	if !ValidateTOTPCode(secret, codeNow, now) {
		t.Fatal("expected current TOTP code to validate")
	}
	if !ValidateTOTPCode(secret, codePrev, now) {
		t.Fatal("expected previous step TOTP code to validate within skew")
	}
	if !ValidateTOTPCode(secret, codeNext, now) {
		t.Fatal("expected next step TOTP code to validate within skew")
	}
	if ValidateTOTPCode(secret, codeTooOld, now) {
		t.Fatal("expected code outside skew window to fail validation")
	}
	if ValidateTOTPCode(secret, "000000", now) && codeNow != "000000" && codePrev != "000000" && codeNext != "000000" {
		t.Fatal("expected arbitrary invalid code to fail")
	}
}

func TestBuildOTPAuthURL(t *testing.T) {
	uri := BuildOTPAuthURL("NaviServer", "admin", "JBSWY3DPEHPK3PXP")
	if !strings.HasPrefix(uri, "otpauth://totp/NaviServer:admin?") {
		t.Fatalf("unexpected otpauth URI prefix: %s", uri)
	}
	for _, part := range []string{"secret=JBSWY3DPEHPK3PXP", "issuer=NaviServer", "digits=6", "period=30", "algorithm=SHA1"} {
		if !strings.Contains(uri, part) {
			t.Fatalf("expected %q in otpauth URI %q", part, uri)
		}
	}
}

func TestRecoveryCodesOneTimeConsumption(t *testing.T) {
	plain, hashes, err := GenerateRecoveryCodes(10)
	if err != nil {
		t.Fatalf("GenerateRecoveryCodes() error: %v", err)
	}
	if len(plain) != 10 || len(hashes) != 10 {
		t.Fatalf("expected 10 codes and hashes, got %d / %d", len(plain), len(hashes))
	}

	// Lowercase and without dash should still match.
	codeNoDash := strings.ToLower(strings.ReplaceAll(plain[0], "-", ""))
	remaining, ok := ConsumeRecoveryCode(hashes, codeNoDash)
	if !ok {
		t.Fatal("expected recovery code to match")
	}
	if len(remaining) != 9 {
		t.Fatalf("expected 9 remaining hashes, got %d", len(remaining))
	}

	// Reusing the same code must fail.
	remaining2, ok2 := ConsumeRecoveryCode(remaining, plain[0])
	if ok2 || len(remaining2) != 9 {
		t.Fatal("expected reused recovery code to be rejected")
	}
}

func TestGenerateAPIKey(t *testing.T) {
	key, prefix, hash, err := GenerateAPIKey()
	if err != nil {
		t.Fatalf("GenerateAPIKey() error: %v", err)
	}
	if !strings.HasPrefix(key, "nvs_") {
		t.Fatalf("expected nvs_ prefix, got %q", key)
	}
	if prefix != key[:12] {
		t.Fatalf("unexpected prefix %q for key %q", prefix, key)
	}
	if hash != HashAPIKey(key) || len(hash) != 64 {
		t.Fatalf("unexpected hash %q", hash)
	}
}
