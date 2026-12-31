package server

import "testing"

func TestIsFutureVersion(t *testing.T) {
	tests := []struct {
		name         string
		current      string
		target       string
		isFuture     bool
		isComparable bool
	}{
		{
			name:         "higher patch is future",
			current:      "1.21.1",
			target:       "1.21.2",
			isFuture:     true,
			isComparable: true,
		},
		{
			name:         "same version is not future",
			current:      "1.21.2",
			target:       "1.21.2",
			isFuture:     false,
			isComparable: true,
		},
		{
			name:         "lower version is not future",
			current:      "1.21.3",
			target:       "1.21.1",
			isFuture:     false,
			isComparable: true,
		},
		{
			name:         "invalid version not comparable",
			current:      "latest",
			target:       "1.21.4",
			isFuture:     false,
			isComparable: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			future, isComparable := isFutureVersion(tc.target, tc.current)
			if future != tc.isFuture {
				t.Fatalf("future mismatch: got %v want %v", future, tc.isFuture)
			}
			if isComparable != tc.isComparable {
				t.Fatalf("comparable mismatch: got %v want %v", isComparable, tc.isComparable)
			}
		})
	}
}

func TestIsHigherSubVersion(t *testing.T) {
	calciteCatalog := []string{"nightly-2026-12-29", "nightly-2026-12-28", "v1.0.2", "v1.0.1", "v1.0.0"}
	tests := []struct {
		name      string
		candidate string
		current   string
		want      bool
	}{
		{"higher calite build", "v1.0.2", "v1.0.1", true},
		{"same calcite build", "v1.0.1", "v1.0.1", false},
		{"lower calcite build", "v1.0.0", "v1.0.1", false},
		{"higher paper build", "224", "18", true},
		{"lower paper build", "12", "18", false},
		{"higher fabric loader", "0.17.0-beta", "0.16.10", true},
		{"higher forge compound", "1.21.10-60.0.2", "1.21.10-60.0.1", true},
		{"release beats prerelease", "0.17.0", "0.17.0-beta", true},
		{"newer nightly by catalog order", "nightly-2026-12-29", "nightly-2026-12-28", true},
		{"older nightly by catalog order", "nightly-2026-12-28", "nightly-2026-12-29", false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := isHigherSubVersion(tc.candidate, tc.current, calciteCatalog); got != tc.want {
				t.Fatalf("isHigherSubVersion(%q, %q) = %v, want %v", tc.candidate, tc.current, got, tc.want)
			}
		})
	}
}
