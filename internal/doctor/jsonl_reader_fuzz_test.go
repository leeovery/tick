package doctor

import (
	"bytes"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/leeovery/tick/internal/testutil"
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

		got := make([]testutil.NumberedLine, len(lines))
		for i, line := range lines {
			got[i] = testutil.NumberedLine{Num: line.LineNum, Text: line.Raw}
		}
		if want := testutil.ReferenceLines(string(content)); !slices.Equal(got, want) {
			t.Errorf("ScanJSONLines(%q) = %+v, want %+v", content, got, want)
		}
	})
}
