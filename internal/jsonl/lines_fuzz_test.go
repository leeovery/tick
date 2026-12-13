package jsonl

import (
	"strings"
	"testing"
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
		got, err := collectLines(t, strings.NewReader(input))
		if err != nil {
			t.Fatalf("Lines(%q) error = %v", input, err)
		}
		want := splitLines(input)
		if len(got) != len(want) {
			t.Fatalf("Lines(%q) = %v, want %v", input, got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("Lines(%q) line %d = {%d, %q}, want {%d, %q}", input, i, got[i].num, got[i].text, want[i].num, want[i].text)
			}
		}
	})
}

// splitLines is Lines' contract read the simple way: split at each "\n",
// drop one "\r" from each line's end, and keep the lines left non-empty, each
// numbered by its place in the input.
func splitLines(input string) []gotLine {
	var lines []gotLine
	for i, text := range strings.Split(input, "\n") {
		if text = strings.TrimSuffix(text, "\r"); text != "" {
			lines = append(lines, gotLine{num: i + 1, text: text})
		}
	}
	return lines
}
