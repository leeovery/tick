package cli

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// linkedWorktree is a git linked worktree whose main checkout was found.
type linkedWorktree struct {
	// root is the directory holding the worktree's .git file.
	root string
	// mainRoot is the main checkout's root.
	mainRoot string
}

// DiscoverTickDir finds the .tick/ directory for startDir and returns its absolute path.
// In a git linked worktree it is the main checkout's .tick/, found at or above the
// directory matching startDir there, so every worktree shares the one list. Anywhere
// else, or where the main checkout holds none, it is the nearest .tick/ at or above
// startDir.
func DiscoverTickDir(startDir string) (string, error) {
	dir, err := filepath.Abs(startDir)
	if err != nil {
		return "", err
	}

	if worktree, ok := findLinkedWorktree(dir); ok {
		if tickDir, ok := findTickDir(worktree.mainCheckoutDir(dir), worktree.mainRoot); ok {
			return tickDir, nil
		}
	}

	if tickDir, ok := findTickDir(dir, ""); ok {
		return tickDir, nil
	}
	return "", errors.New("not a tick project (no .tick directory found)")
}

// findLinkedWorktree reports the git linked worktree holding the absolute directory dir,
// read from the worktree's .git file and git's common directory without running git.
// It reports false wherever no main checkout can be found: outside git, in a main
// checkout, in a submodule, under a bare repository, or where those files are unreadable
// or malformed.
func findLinkedWorktree(dir string) (linkedWorktree, bool) {
	root, ok := walkUp(dir, "", hasGitEntry)
	if !ok {
		return linkedWorktree{}, false
	}

	gitFile := filepath.Join(root, ".git")
	if info, err := os.Stat(gitFile); err != nil || !info.Mode().IsRegular() {
		return linkedWorktree{}, false
	}

	gitDir, ok := readGitPointer(gitFile, "gitdir: ")
	if !ok {
		return linkedWorktree{}, false
	}

	commonDir, ok := readGitPointer(filepath.Join(gitDir, "commondir"), "")
	if !ok || filepath.Base(commonDir) != ".git" {
		return linkedWorktree{}, false
	}

	return linkedWorktree{root: root, mainRoot: filepath.Dir(commonDir)}, true
}

// mainCheckoutDir maps dir, which lies at or below the worktree's root, to the directory
// at the same place in the main checkout. That directory need not exist.
func (w linkedWorktree) mainCheckoutDir(dir string) string {
	rel, err := filepath.Rel(w.root, dir)
	if err != nil {
		return w.mainRoot
	}
	return filepath.Join(w.mainRoot, rel)
}

// readGitPointer reads a one-line git pointer file, such as a worktree's .git file or a
// gitdir's commondir, and returns the path after prefix, resolved against the file's own
// directory when relative. Trailing newlines and carriage returns are ignored.
func readGitPointer(file, prefix string) (string, bool) {
	data, err := os.ReadFile(file)
	if err != nil {
		return "", false
	}

	path, ok := strings.CutPrefix(strings.TrimRight(string(data), "\r\n"), prefix)
	if !ok || path == "" {
		return "", false
	}

	if !filepath.IsAbs(path) {
		path = filepath.Join(filepath.Dir(file), path)
	}
	return filepath.Clean(path), true
}

// findTickDir returns the nearest .tick/ directory at or above dir, looking no higher than
// ceiling; an empty ceiling looks as far as the filesystem root.
func findTickDir(dir, ceiling string) (string, bool) {
	owner, ok := walkUp(dir, ceiling, hasTickDir)
	if !ok {
		return "", false
	}
	return filepath.Join(owner, ".tick"), true
}

// walkUp returns the nearest directory at or above dir for which found reports true,
// looking no higher than ceiling; an empty ceiling looks as far as the filesystem root.
func walkUp(dir, ceiling string, found func(dir string) bool) (string, bool) {
	for {
		if found(dir) {
			return dir, true
		}

		parent := filepath.Dir(dir)
		if dir == ceiling || parent == dir {
			return "", false
		}
		dir = parent
	}
}

// hasGitEntry reports whether dir holds a .git entry of any kind.
func hasGitEntry(dir string) bool {
	_, err := os.Lstat(filepath.Join(dir, ".git"))
	return err == nil
}

// hasTickDir reports whether dir holds a .tick directory.
func hasTickDir(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, ".tick"))
	return err == nil && info.IsDir()
}
