package doctor

import (
	"bytes"
	"io"
	"strings"
	"testing"
)

func FuzzScanJSONLines(f *testing.F) {
	for _, seed := range []string{
		"",
		"{\"id\":\"abc\"}\n\n\n{\"id\":\"def\"}\n",
		"{\"id\":\"abc\",\"status\":\"open\"}\n",
		"not json\n",
		"   \n\t\n{\"id\":\"abc\"}\n",
		`{"id":"abc","description":"` + strings.Repeat("d", 70000) + "\"}\n{\"id\":\"def\"}\n",
		"{\"id\":\"abc\"}\r\n\r\n{\"id\":\"def\"}\n\r",
		"\r\n{\"id\":\"abc\"}\r\n\n  \n{\"id\":\"def\"}\n\r\n\t\r\nnot json",
		"{\"id\":\"tick-bbb222\",\"status\":\"open\"}\n",
	} {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, content []byte) {
		ctx := WithTasksOpener(t.Context(), func(string) (io.ReadCloser, error) {
			return io.NopCloser(bytes.NewReader(content)), nil
		})

		lines, err := ScanJSONLines(ctx, "tick")
		if err != nil {
			t.Fatalf("ScanJSONLines(%q) error = %v", content, err)
		}

		physical := strings.Split(string(content), "\n")
		next := 1
		for _, line := range lines {
			if line.LineNum < next || line.LineNum > len(physical) {
				t.Fatalf("ScanJSONLines(%q) gave line %d after line %d, of %d", content, line.LineNum, next-1, len(physical))
			}
			assertSkippedLinesEmpty(t, content, physical[next-1:line.LineNum-1], next)
			if want := strings.TrimSuffix(physical[line.LineNum-1], "\r"); line.Raw != want {
				t.Errorf("ScanJSONLines(%q) line %d = %q, want %q", content, line.LineNum, line.Raw, want)
			}
			next = line.LineNum + 1
		}
		assertSkippedLinesEmpty(t, content, physical[next-1:], next)
	})
}

// assertSkippedLinesEmpty checks that every line a scan passed over, numbered
// from first, is empty once one "\r" is dropped from its end.
func assertSkippedLinesEmpty(t *testing.T, content []byte, skipped []string, first int) {
	t.Helper()
	for i, text := range skipped {
		if strings.TrimSuffix(text, "\r") != "" {
			t.Errorf("ScanJSONLines(%q) skipped line %d, %q", content, first+i, text)
		}
	}
}
