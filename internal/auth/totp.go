package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"net/url"
	"strings"
	"time"
)

const (
	TOTPPeriod = 30
	TOTPDigits = 6
	TOTPSkew   = 1
)

// GenerateTOTPSecret generates a cryptographically random 20-byte Base32 secret (no padding).
func GenerateTOTPSecret() (string, error) {
	raw := make([]byte, 20)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(raw), nil
}

// BuildOTPAuthURL constructs a standard otpauth://totp/... URI.
func BuildOTPAuthURL(issuer, accountName, secret string) string {
	label := url.PathEscape(issuer + ":" + accountName)
	q := url.Values{}
	q.Set("secret", secret)
	q.Set("issuer", issuer)
	q.Set("algorithm", "SHA1")
	q.Set("digits", fmt.Sprintf("%d", TOTPDigits))
	q.Set("period", fmt.Sprintf("%d", TOTPPeriod))
	return fmt.Sprintf("otpauth://totp/%s?%s", label, q.Encode())
}

// GenerateTOTPCode generates a 6-digit RFC 6238 TOTP code for the given secret and time.
func GenerateTOTPCode(secret string, t time.Time) (string, error) {
	cleanSecret := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(secret), " ", ""))
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(cleanSecret)
	if err != nil {
		// Try standard padded base32 as fallback.
		key, err = base32.StdEncoding.DecodeString(cleanSecret)
		if err != nil {
			return "", fmt.Errorf("invalid totp secret: %w", err)
		}
	}

	counter := uint64(t.Unix() / TOTPPeriod)
	return generateHOTP(key, counter), nil
}

func generateHOTP(key []byte, counter uint64) string {
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], counter)

	mac := hmac.New(sha1.New, key)
	mac.Write(buf[:])
	sum := mac.Sum(nil)

	offset := sum[len(sum)-1] & 0x0f
	codeInt := (uint32(sum[offset]&0x7f) << 24) |
		(uint32(sum[offset+1]) << 16) |
		(uint32(sum[offset+2]) << 8) |
		uint32(sum[offset+3])

	mod := uint32(1)
	for i := 0; i < TOTPDigits; i++ {
		mod *= 10
	}
	return fmt.Sprintf("%0*d", TOTPDigits, codeInt%mod)
}

// ValidateTOTPCode validates a 6-digit TOTP code allowing +-1 time step skew.
func ValidateTOTPCode(secret, code string, t time.Time) bool {
	code = strings.TrimSpace(code)
	if len(code) != TOTPDigits {
		return false
	}

	for delta := -TOTPSkew; delta <= TOTPSkew; delta++ {
		checkTime := t.Add(time.Duration(delta*TOTPPeriod) * time.Second)
		expected, err := GenerateTOTPCode(secret, checkTime)
		if err != nil {
			return false
		}
		if subtle.ConstantTimeCompare([]byte(code), []byte(expected)) == 1 {
			return true
		}
	}
	return false
}

// GenerateRecoveryCodes generates count one-time recovery codes (XXXX-XXXX) and their SHA-256 hashes.
func GenerateRecoveryCodes(count int) ([]string, []string, error) {
	plain := make([]string, 0, count)
	hashes := make([]string, 0, count)
	for i := 0; i < count; i++ {
		buf := make([]byte, 4)
		if _, err := rand.Read(buf); err != nil {
			return nil, nil, err
		}
		rawHex := strings.ToUpper(hex.EncodeToString(buf))
		formatted := rawHex[:4] + "-" + rawHex[4:]
		plain = append(plain, formatted)
		hashes = append(hashes, HashRecoveryCode(formatted))
	}
	return plain, hashes, nil
}

// HashRecoveryCode normalizes and SHA-256 hashes a recovery code.
func HashRecoveryCode(code string) string {
	normalized := strings.ToUpper(strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(code), "-", ""), " ", ""))
	sum := sha256.Sum256([]byte(normalized))
	return hex.EncodeToString(sum[:])
}

// ConsumeRecoveryCode checks if code matches any stored hash. If matched, returns
// the remaining hashes and true.
func ConsumeRecoveryCode(storedHashes []string, code string) ([]string, bool) {
	targetHash := HashRecoveryCode(code)
	for i, h := range storedHashes {
		if subtle.ConstantTimeCompare([]byte(h), []byte(targetHash)) == 1 {
			remaining := make([]string, 0, len(storedHashes)-1)
			remaining = append(remaining, storedHashes[:i]...)
			remaining = append(remaining, storedHashes[i+1:]...)
			return remaining, true
		}
	}
	return storedHashes, false
}

// GenerateAPIKey creates a new Personal API Key with "nvs_" prefix, returning
// (plaintextKey, prefix, sha256HexHash, error).
func GenerateAPIKey() (string, string, string, error) {
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return "", "", "", err
	}
	key := "nvs_" + hex.EncodeToString(buf)
	prefix := key[:12]
	hash := HashAPIKey(key)
	return key, prefix, hash, nil
}

// HashAPIKey returns the SHA-256 hex digest of an API key.
func HashAPIKey(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}
