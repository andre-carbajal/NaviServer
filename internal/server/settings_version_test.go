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
