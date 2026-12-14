package testutil_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/leeovery/tick/internal/testutil"
)

func TestAssertDirHolds(t *testing.T) {
	t.Run("it passes on a directory holding exactly the names given", func(t *testing.T) {
		dir := t.TempDir()
		for _, name := range []string{"a", "b"} {
			if err := os.WriteFile(filepath.Join(dir, name), nil, 0o644); err != nil {
				t.Fatalf("write %s: %v", name, err)
			}
		}
		testutil.AssertDirHolds(t, dir, "a", "b")
	})

	t.Run("it fails on a directory holding a name not given", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "stray"), nil, 0o644); err != nil {
			t.Fatalf("write: %v", err)
		}
		inner := &testing.T{}
		testutil.AssertDirHolds(inner, dir)
		if !inner.Failed() {
			t.Error("AssertDirHolds passed a directory holding a stray file")
		}
	})
}
