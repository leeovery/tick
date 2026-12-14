package cli

import (
	"errors"
	"io/fs"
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
// Inside a git linked worktree it is the main checkout's .tick/, found at or above the
// directory matching startDir there, so every worktree shares the one list; a repository
// nested in the worktree keeps a .tick/ of its own. Anywhere else, or where the main
// checkout holds none, it is the nearest .tick/ at or above startDir. Where there
// is none, its error's fix is tick init.
func DiscoverTickDir(startDir string) (string, error) {
	dir, err := filepath.Abs(startDir)
	if err != nil {
		return "", err
	}

	if tickDir, ok := findRepositoryTickDir(dir); ok {
		return tickDir, nil
	}
	if tickDir, ok := findTickDir(dir, ""); ok {
		return tickDir, nil
	}
	return "", withFix(errors.New("not a tick project (no .tick directory found)"), "Run tick init to make one.")
}

// findRepositoryTickDir searches the git repositories holding the absolute directory dir,
// nearest first. A linked worktree settles it with its main checkout's .tick/. Any other
// repository's own .tick/, between dir and that repository's root, is its list; with none,
// the search moves on to the repository holding it. It reports false where no repository
// settles it: outside git, where none holds a .tick/, or where a linked worktree's main
// checkout holds none.
func findRepositoryTickDir(dir string) (string, bool) {
	low := dir
	for {
		root, ok := walkUp(low, "", hasNonSubmoduleGitEntry)
		if !ok {
			return "", false
		}
		if worktree, ok := linkedWorktreeAt(root); ok {
			return findMainCheckoutTickDir(worktree.mainCheckoutDir(dir), worktree.mainRoot)
		}
		if tickDir, ok := findTickDir(low, root); ok {
			return tickDir, true
		}

		parent := filepath.Dir(root)
		if parent == root {
			return "", false
		}
		low = parent
	}
}

// findMainCheckoutTickDir returns the nearest .tick/ at or above dir, a directory in the
// main checkout rooted at mainRoot, looking no higher than mainRoot. A .tick/ inside a
// repository nested in the main checkout is that repository's list, so the search passes
// over every .tick/ at or below the outermost such repository's root. A submodule is
// part of the repository holding it, whether its .git is a pointer file or, never
// absorbed, a directory at a path its holder's .gitmodules lists.
func findMainCheckoutTickDir(dir, mainRoot string) (string, bool) {
	gitmodules := gitmodulesByHolder{}
	isRepositoryRoot := func(candidate string) bool {
		return hasNonSubmoduleGitEntry(candidate) && !gitmodules.holderLists(candidate, mainRoot)
	}

	low := dir
	for {
		root, ok := walkUp(low, mainRoot, isRepositoryRoot)
		if !ok || root == mainRoot {
			return findTickDir(low, mainRoot)
		}
		low = filepath.Dir(root)
	}
}

// gitmodulesByHolder keeps the submodule paths each repository's .gitmodules lists, read
// at most once per search.
type gitmodulesByHolder map[string]submodulePaths

// holderLists reports whether dir, below mainRoot, is a submodule its holder lists in its
// .gitmodules. The holder is the nearest .git entry above dir, of any kind, at or below
// mainRoot.
func (byHolder gitmodulesByHolder) holderLists(dir, mainRoot string) bool {
	if dir == mainRoot {
		return false
	}
	holder, ok := walkUp(filepath.Dir(dir), mainRoot, hasGitEntry)
	if !ok {
		return false
	}

	paths, read := byHolder[holder]
	if !read {
		paths = readSubmodulePaths(holder)
		byHolder[holder] = paths
	}
	return paths.lists(holder, dir)
}

// findLinkedWorktree reports the git linked worktree that is the nearest repository
// holding the absolute directory dir, looking past submodules to the work tree holding
// them.
func findLinkedWorktree(dir string) (linkedWorktree, bool) {
	root, ok := walkUp(dir, "", hasNonSubmoduleGitEntry)
	if !ok {
		return linkedWorktree{}, false
	}
	return linkedWorktreeAt(root)
}

// linkedWorktreeAt reports the git linked worktree whose .git file is in root, read from
// that file and git's common directory without running git. It reports false wherever
// no main checkout can be found: a .git directory, a bare repository, or files that are
// unreadable or malformed.
func linkedWorktreeAt(root string) (linkedWorktree, bool) {
	gitDir, ok := readGitFile(root)
	if !ok {
		return linkedWorktree{}, false
	}

	commonDir, ok := readGitPointer(filepath.Join(gitDir, "commondir"), "")
	if !ok || filepath.Base(commonDir) != ".git" || isBareRepository(commonDir) {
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

// readGitFile returns the gitdir named by the .git file in root. It reports false when
// root's .git is not a regular file, or names no gitdir that exists.
func readGitFile(root string) (string, bool) {
	gitFile := filepath.Join(root, ".git")
	if info, err := os.Stat(gitFile); err != nil || !info.Mode().IsRegular() {
		return "", false
	}

	gitDir, ok := readGitPointer(gitFile, "gitdir: ")
	if !ok {
		return "", false
	}
	if info, err := os.Stat(gitDir); err != nil || !info.IsDir() {
		return "", false
	}
	return gitDir, true
}

// readGitPointer reads a one-line git pointer file, such as a worktree's .git file or a
// gitdir's commondir, and returns the path after prefix. Trailing newlines and carriage
// returns are ignored. A relative path is resolved, as git resolves it, against the real
// location of the file's directory, so a symlink on the way to the file can't divert it.
func readGitPointer(file, prefix string) (string, bool) {
	data, err := os.ReadFile(file)
	if err != nil {
		return "", false
	}

	path, ok := strings.CutPrefix(strings.TrimRight(string(data), "\r\n"), prefix)
	if !ok || path == "" {
		return "", false
	}
	if filepath.IsAbs(path) {
		return filepath.Clean(path), true
	}

	base, err := filepath.EvalSymlinks(filepath.Dir(file))
	if err != nil {
		return "", false
	}
	return filepath.Join(base, path), true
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

// hasNonSubmoduleGitEntry reports whether dir holds a .git entry other than a
// submodule's. A submodule's .git file names a gitdir holding no commondir.
func hasNonSubmoduleGitEntry(dir string) bool {
	if !hasGitEntry(dir) {
		return false
	}
	gitDir, ok := readGitFile(dir)
	if !ok {
		return true
	}
	_, err := os.Lstat(filepath.Join(gitDir, "commondir"))
	return !errors.Is(err, fs.ErrNotExist)
}

// hasTickDir reports whether dir holds a .tick directory.
func hasTickDir(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, ".tick"))
	return err == nil && info.IsDir()
}
