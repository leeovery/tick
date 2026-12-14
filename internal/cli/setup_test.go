package cli

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"testing"
)

// dirSnapshot returns every entry under dir, keyed by its path relative to dir,
// each valued by its mode and contents, so two snapshots differ when anything
// under dir was created, removed or changed.
func dirSnapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	snapshot := make(map[string]string)
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		entry := info.Mode().String()
		if d.Type().IsRegular() {
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			entry += "\n" + string(data)
		}
		snapshot[rel] = entry
		return nil
	})
	if err != nil {
		t.Fatalf("snapshot %s: %v", dir, err)
	}
	return snapshot
}

func TestSetup(t *testing.T) {
	t.Run("it prints the setup guide and exits 0 in a project", func(t *testing.T) {
		dir, _ := setupTickProject(t)

		stdout, stderr, exitCode := runTick(t, dir, "setup")

		if exitCode != 0 || stdout != setupGuide || stderr != "" {
			t.Errorf("tick setup = %d, stdout %q, stderr %q; want 0, the guide and nothing", exitCode, stdout, stderr)
		}
	})

	t.Run("it prints the setup guide outside any project", func(t *testing.T) {
		dir := t.TempDir()

		stdout, stderr, exitCode := runTick(t, dir, "setup")

		if exitCode != 0 || stdout != setupGuide || stderr != "" {
			t.Errorf("tick setup = %d, stdout %q, stderr %q; want 0, the guide and nothing", exitCode, stdout, stderr)
		}
	})

	t.Run("it writes nothing", func(t *testing.T) {
		tests := []struct {
			name string
			seed func(t *testing.T) string
		}{
			{name: "in a project", seed: func(t *testing.T) string { dir, _ := setupTickProject(t); return dir }},
			{name: "outside a project", seed: emptyDir},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				dir := tt.seed(t)
				before := dirSnapshot(t, dir)

				if _, stderr, exitCode := runTick(t, dir, "setup"); exitCode != 0 {
					t.Fatalf("tick setup exit code = %d, want 0; stderr = %q", exitCode, stderr)
				}

				if after := dirSnapshot(t, dir); !maps.Equal(before, after) {
					t.Errorf("tick setup changed the directory: before %v, after %v", before, after)
				}
			})
		}
	})

	t.Run("it prints the same guide whatever format flag is given", func(t *testing.T) {
		for _, flag := range []string{"--json", "--toon", "--pretty"} {
			t.Run(flag, func(t *testing.T) {
				stdout, stderr, exitCode := runTick(t, t.TempDir(), "setup", flag)

				if exitCode != 0 || stdout != setupGuide || stderr != "" {
					t.Errorf("tick setup %s = %d, stdout %q, stderr %q; want 0, the guide and nothing", flag, exitCode, stdout, stderr)
				}
			})
		}
	})

	t.Run("it rejects a flag of its own", func(t *testing.T) {
		_, stderr, exitCode := runTick(t, t.TempDir(), "setup", "--force")

		if exitCode != 2 {
			t.Errorf("tick setup --force exit code = %d, want 2", exitCode)
		}
		if want := `Error: unknown flag "--force" for "setup"` + "\n" + `Run tick help setup for usage.` + "\n"; stderr != want {
			t.Errorf("tick setup --force stderr = %q, want %q", stderr, want)
		}
	})
}
