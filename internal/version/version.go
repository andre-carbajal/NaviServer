package version

import (
	"strings"
)

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func compareDecimalStrings(a, b string) int {
	a = strings.TrimLeft(a, "0")
	b = strings.TrimLeft(b, "0")
	if len(a) != len(b) {
		if len(a) < len(b) {
			return -1
		}
		return 1
	}
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

// ParseNumericParts parses a dotted numeric version string (stripping an optional "v"
// prefix and any "-prerelease" or "+build" suffix) into digit-only segments.
func ParseNumericParts(v string) ([]string, bool) {
	trimmed := strings.TrimSpace(v)
	if trimmed == "" {
		return nil, false
	}
	trimmed = strings.TrimPrefix(trimmed, "v")
	if idx := strings.IndexAny(trimmed, "-+"); idx >= 0 {
		trimmed = trimmed[:idx]
	}
	segments := strings.Split(trimmed, ".")
	if len(segments) == 0 {
		return nil, false
	}
	for _, seg := range segments {
		if !isDigits(seg) {
			return nil, false
		}
	}
	return segments, true
}

// CompareNumeric compares two numeric dotted version strings of arbitrary integer width.
// Missing trailing components are treated as "0" (e.g. "1.2" == "1.2.0").
// Returns (cmp, true) when both versions are valid, or (0, false) otherwise.
func CompareNumeric(a, b string) (int, bool) {
	aParts, okA := ParseNumericParts(a)
	bParts, okB := ParseNumericParts(b)
	if !okA || !okB {
		return 0, false
	}
	return CompareSegmentSlices(aParts, bParts), true
}

// CompareSegmentSlices compares two digit-string version slices component-wise,
// padding missing trailing components with "0".
func CompareSegmentSlices(a, b []string) int {
	maxLen := max(len(a), len(b))
	for i := range maxLen {
		av, bv := "0", "0"
		if i < len(a) {
			av = a[i]
		}
		if i < len(b) {
			bv = b[i]
		}
		if cmp := compareDecimalStrings(av, bv); cmp != 0 {
			return cmp
		}
	}
	return 0
}

// CompareBestEffort compares two version strings numerically using arbitrary-precision
// digit comparison where possible, treating non-numeric segments as "0".
func CompareBestEffort(a, b string) int {
	if cmp, ok := CompareNumeric(a, b); ok {
		return cmp
	}
	parts1 := strings.Split(strings.TrimPrefix(strings.TrimSpace(a), "v"), ".")
	parts2 := strings.Split(strings.TrimPrefix(strings.TrimSpace(b), "v"), ".")
	maxLen := max(len(parts1), len(parts2))
	for i := range maxLen {
		s1, s2 := "0", "0"
		if i < len(parts1) && isDigits(parts1[i]) {
			s1 = parts1[i]
		}
		if i < len(parts2) && isDigits(parts2[i]) {
			s2 = parts2[i]
		}
		if cmp := compareDecimalStrings(s1, s2); cmp != 0 {
			return cmp
		}
	}
	return 0
}
