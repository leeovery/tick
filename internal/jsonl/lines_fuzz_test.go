package jsonl

import (
	"slices"
	"strings"
	"testing"

	"github.com/leeovery/tick/internal/testutil"
)

func FuzzLines(f *testing.F) {
	for _, seed := range []string{
		"",
		"a\n" + strings.Repeat("x", 70000) + "\nb\n",
		"a\n" + strings.Repeat("y", 70000),
		"a\r\nb\r\n",
		"a\r\r\nb\n",
		"a\rb\n",
		"a\nb",
		"a\nb\r",
		"a\n\r",
		"\na\n\n\r\nb\n\n",
		"a\n\n   \n",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, input string) {
		var got []testutil.NumberedLine
		for line, err := range Lines(strings.NewReader(input)) {
			if err != nil {
				t.Fatalf("Lines(%q) error = %v", input, err)
			}
			got = append(got, testutil.NumberedLine{Num: line.Num, Text: string(line.Text)})
		}
		if want := testutil.ReferenceLines(input); !slices.Equal(got, want) {
			t.Errorf("Lines(%q) = %+v, want %+v", input, got, want)
		}
	})
}
