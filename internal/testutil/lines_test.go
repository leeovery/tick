package testutil_test

import (
	"slices"
	"testing"

	"github.com/leeovery/tick/internal/testutil"
)

func TestReferenceLines(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  []testutil.NumberedLine
	}{
		{"reads nothing from empty input", "", nil},
		{"numbers lines by place, skipping empty ones", "\na\n\n\r\nb\n\n", []testutil.NumberedLine{{2, "a"}, {5, "b"}}},
		{"drops only one carriage return from a line's end", "a\r\r\nb\r", []testutil.NumberedLine{{1, "a\r"}, {2, "b"}}},
		{"keeps a whitespace-only line", "a\n   \n", []testutil.NumberedLine{{1, "a"}, {2, "   "}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := testutil.ReferenceLines(tt.input); !slices.Equal(got, tt.want) {
				t.Errorf("ReferenceLines(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}
