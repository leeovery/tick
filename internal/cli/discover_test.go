package cli

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// realTempDir returns a test temp directory by its real path. Discovery resolves symlinks
// on the way to a relative gitdir or commondir, so fixtures built under the real path
// compare equal to what it finds wherever the system temp directory is a symlink.
func realTempDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatalf("failed to resolve temp dir: %v", err)
	}
	return dir
}

// newMainCheckout builds a main checkout at <temp>/main holding a .git directory and
// returns its root. The temp directory above it is free for siblings such as worktrees.
func newMainCheckout(t *testing.T) string {
	t.Helper()
	main := filepath.Join(realTempDir(t), "main")
	mkdirAll(t, filepath.Join(main, ".git"))
	return main
}

// addLinkedWorktree lays out a linked worktree of main at path as git worktree add does:
// a gitdir under main's .git/worktrees holding a commondir of "../..", and a .git file at
// path pointing at it by absolute path. It returns path.
func addLinkedWorktree(t *testing.T, main, path string) string {
	t.Helper()
	gitDir := addWorktreeGitDir(t, filepath.Join(main, ".git"), filepath.Base(path), "../..\n")
	writeGitFile(t, path, "gitdir: "+gitDir+"\n")
	return path
}

// addWorktreeGitDir builds the gitdir git keeps for the worktree name under commonDir,
// holding a commondir file with the given content, and returns its path.
func addWorktreeGitDir(t *testing.T, commonDir, name, commondir string) string {
	t.Helper()
	gitDir := filepath.Join(commonDir, "worktrees", name)
	mkdirAll(t, gitDir)
	writeTestFile(t, filepath.Join(gitDir, "commondir"), commondir)
	return gitDir
}

// addSubmodule lays out a submodule checked out at path whose gitdir, holding no
// commondir, is gitDir. Its .git file names gitDir relative to path, as git writes it.
func addSubmodule(t *testing.T, path, gitDir string) {
	t.Helper()
	mkdirAll(t, gitDir)
	mkdirAll(t, path)
	rel, err := filepath.Rel(path, gitDir)
	if err != nil {
		t.Fatalf("failed to relate %s to %s: %v", gitDir, path, err)
	}
	writeGitFile(t, path, "gitdir: "+rel+"\n")
}

// writeGitFile writes content as the .git file at worktree's root, creating the root.
func writeGitFile(t *testing.T, worktree, content string) {
	t.Helper()
	mkdirAll(t, worktree)
	writeTestFile(t, filepath.Join(worktree, ".git"), content)
}

// addTickDir creates a .tick directory holding an empty tasks.jsonl in dir and returns
// its path.
func addTickDir(t *testing.T, dir string) string {
	t.Helper()
	tickDir := filepath.Join(dir, ".tick")
	mkdirAll(t, tickDir)
	writeTestFile(t, filepath.Join(tickDir, "tasks.jsonl"), "")
	return tickDir
}

func mkdirAll(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatalf("failed to create %s: %v", dir, err)
	}
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatalf("failed to write %s: %v", path, err)
	}
}

func symlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Fatalf("failed to link %s to %s: %v", link, target, err)
	}
}

// assertDiscovers checks that DiscoverTickDir finds want from startDir.
func assertDiscovers(t *testing.T, startDir, want string) {
	t.Helper()
	got, err := DiscoverTickDir(startDir)
	if err != nil {
		t.Fatalf("DiscoverTickDir(%q) returned error: %v", startDir, err)
	}
	if got != want {
		t.Errorf("DiscoverTickDir(%q) = %q, want %q", startDir, got, want)
	}
}

func TestDiscoverTickDirInGit(t *testing.T) {
	t.Run("it finds the main checkout's .tick/ from a linked worktree's root", func(t *testing.T) {
		main := newMainCheckout(t)
		mainTick := addTickDir(t, main)
		worktree := addLinkedWorktree(t, main, filepath.Join(filepath.Dir(main), "wt"))
		addTickDir(t, worktree)

		assertDiscovers(t, worktree, mainTick)
	})

	t.Run("it finds the main checkout's .tick/ from a linked worktree's subdirectory", func(t *testing.T) {
		main := newMainCheckout(t)
		mainTick := addTickDir(t, main)
		mkdirAll(t, filepath.Join(main, "internal", "cli"))
		worktree := addLinkedWorktree(t, main, filepath.Join(filepath.Dir(main), "wt"))
		addTickDir(t, worktree)
		sub := filepath.Join(worktree, "internal", "cli")
		mkdirAll(t, sub)

		assertDiscovers(t, sub, mainTick)
	})

	t.Run("it finds the main checkout's .tick/ from a directory only the branch has", func(t *testing.T) {
		main := newMainCheckout(t)
		mainTick := addTickDir(t, main)
		worktree := addLinkedWorktree(t, main, filepath.Join(filepath.Dir(main), "wt"))
		addTickDir(t, worktree)
		branchOnly := filepath.Join(worktree, "new", "feature")
		mkdirAll(t, branchOnly)

		assertDiscovers(t, branchOnly, mainTick)
	})

	t.Run("it finds the .tick/ nearest the matching directory in the main checkout", func(t *testing.T) {
		main := newMainCheckout(t)
		addTickDir(t, main)
		nestedTick := addTickDir(t, filepath.Join(main, "service"))
		worktree := addLinkedWorktree(t, main, filepath.Join(filepath.Dir(main), "wt"))
		sub := filepath.Join(worktree, "service", "api")
		mkdirAll(t, sub)

		assertDiscovers(t, sub, nestedTick)
	})

	t.Run("it passes over a .tick/ inside a repository nested in the main checkout", func(t *testing.T) {
		main := newMainCheckout(t)
		mainTick := addTickDir(t, main)
		for _, repo := range []string{"vendor/lib", "nr", "a", "a/b/c"} {
			mkdirAll(t, filepath.Join(main, filepath.FromSlash(repo), ".git"))
		}
		for _, owner := range []string{"vendor/lib", "nr", "a/b", "a/b/c"} {
			addTickDir(t, filepath.Join(main, filepath.FromSlash(owner)))
		}
		worktree := addLinkedWorktree(t, main, filepath.Join(filepath.Dir(main), "wt"))
		separateClone := filepath.Join(worktree, "vendor", "lib")
		mkdirAll(t, filepath.Join(separateClone, ".git"))
		for _, start := range []string{"vendor/lib/src", "nr", "a/b/c/x"} {
			dir := filepath.Join(worktree, filepath.FromSlash(start))
			mkdirAll(t, dir)

			assertDiscovers(t, dir, mainTick)
		}
	})

	t.Run("it finds a .tick/ above a repository nested in the main checkout", func(t *testing.T) {
		main := newMainCheckout(t)
		addTickDir(t, main)
		aboveTick := addTickDir(t, filepath.Join(main, "a"))
		mkdirAll(t, filepath.Join(main, "a", "b", ".git"))
		worktree := addLinkedWorktree(t, main, filepath.Join(filepath.Dir(main), "wt"))
		start := filepath.Join(worktree, "a", "b", "c")
		mkdirAll(t, start)

		assertDiscovers(t, start, aboveTick)
	})

	// newUnabsorbedSubmodule builds a main checkout holding a .tick/ and, at libs/sub, a
	// submodule whose .git is a directory and which holds its own .tick/; its .gitmodules
	// holds gitmodules. It adds a linked worktree whose checkout of the submodule is a
	// pointer file, and returns a directory inside that checkout, the main checkout's
	// .tick/ and the submodule's.
	newUnabsorbedSubmodule := func(t *testing.T, gitmodules string) (start, mainTick, submoduleTick string) {
		t.Helper()
		main := newMainCheckout(t)
		mainTick = addTickDir(t, main)
		submodule := filepath.Join(main, "libs", "sub")
		mkdirAll(t, filepath.Join(submodule, ".git"))
		submoduleTick = addTickDir(t, submodule)
		writeTestFile(t, filepath.Join(main, ".gitmodules"), gitmodules)
		worktree := addLinkedWorktree(t, main, filepath.Join(filepath.Dir(main), "wt"))
		worktreeSubmodule := filepath.Join(worktree, "libs", "sub")
		addSubmodule(t, worktreeSubmodule, filepath.Join(main, ".git", "worktrees", "wt", "modules", "libs", "sub"))
		start = filepath.Join(worktreeSubmodule, "src")
		mkdirAll(t, start)
		return start, mainTick, submoduleTick
	}

	t.Run("it treats a .git directory at a path .gitmodules lists as a submodule of the main checkout", func(t *testing.T) {
		cases := map[string]string{
			"as git writes it":           "[submodule \"libs/sub\"]\n\tpath = libs/sub\n\turl = ../sub\n",
			"quoted path":                "[submodule \"libs/sub\"]\n\tpath = \"libs/sub\"\n",
			"comments":                   "# vendored\n[submodule \"libs/sub\"] ; the library\n\tpath = libs/sub # checked out here\n",
			"mixed-case section and key": "[Submodule \"libs/sub\"]\n\tPath = libs/sub\n",
			"path on the header line":    "[submodule \"libs/sub\"] path = libs/sub\n",
			"old dotted section":         "[submodule.sub]\n\tpath = libs/sub\n",
		}
		for name, gitmodules := range cases {
			t.Run(name, func(t *testing.T) {
				start, _, submoduleTick := newUnabsorbedSubmodule(t, gitmodules)

				assertDiscovers(t, start, submoduleTick)
			})
		}
	})

	t.Run("it passes over a nested repository .gitmodules does not list as a submodule", func(t *testing.T) {
		cases := map[string]string{
			"another path":                "[submodule \"other\"]\n\tpath = other\n",
			"path outside submodule":      "[remote \"origin\"]\n\tpath = libs/sub\n",
			"unnamed submodule section":   "[submodule]\n\tpath = libs/sub\n",
			"commented-out path":          "[submodule \"libs/sub\"]\n\t# path = libs/sub\n",
			"the path under another key":  "[submodule \"libs/sub\"]\n\turl = libs/sub\n",
			"dotted section with no name": "[submodule.]\n\tpath = libs/sub\n",
			"another dotted section":      "[remote.origin]\n\tpath = libs/sub\n",
		}
		for name, gitmodules := range cases {
			t.Run(name, func(t *testing.T) {
				start, mainTick, _ := newUnabsorbedSubmodule(t, gitmodules)

				assertDiscovers(t, start, mainTick)
			})
		}
	})

	t.Run("it asks the repository holding a .git directory whether it lists it as a submodule", func(t *testing.T) {
		cases := map[string]struct {
			deepAbsorbed   bool // deep's .git is a pointer file rather than a directory
			mainGitmodules string
			deepGitmodules string
			reachesInner   bool
		}{
			"listed by a submodule in place": {
				mainGitmodules: "[submodule \"deep\"]\n\tpath = deep\n",
				deepGitmodules: "[submodule \"inner2\"]\n\tpath = inner2\n",
				reachesInner:   true,
			},
			"listed by an absorbed submodule": {
				deepAbsorbed:   true,
				mainGitmodules: "[submodule \"deep\"]\n\tpath = deep\n",
				deepGitmodules: "[submodule \"inner2\"]\n\tpath = inner2\n",
				reachesInner:   true,
			},
			"unlisted by the submodule holding it": {
				mainGitmodules: "[submodule \"deep\"]\n\tpath = deep\n",
				deepGitmodules: "[submodule \"other\"]\n\tpath = other\n",
			},
			"listed only by the main checkout": {
				mainGitmodules: "[submodule \"deep\"]\n\tpath = deep\n[submodule \"inner2\"]\n\tpath = deep/inner2\n",
			},
		}
		for name, tc := range cases {
			t.Run(name, func(t *testing.T) {
				main := newMainCheckout(t)
				addTickDir(t, main)
				writeTestFile(t, filepath.Join(main, ".gitmodules"), tc.mainGitmodules)
				deep := filepath.Join(main, "deep")
				if tc.deepAbsorbed {
					addSubmodule(t, deep, filepath.Join(main, ".git", "modules", "deep"))
				} else {
					mkdirAll(t, filepath.Join(deep, ".git"))
				}
				deepTick := addTickDir(t, deep)
				writeTestFile(t, filepath.Join(deep, ".gitmodules"), tc.deepGitmodules)
				inner := filepath.Join(deep, "inner2")
				mkdirAll(t, filepath.Join(inner, ".git"))
				innerTick := addTickDir(t, inner)
				worktree := addLinkedWorktree(t, main, filepath.Join(filepath.Dir(main), "wt"))
				worktreeModules := filepath.Join(main, ".git", "worktrees", "wt", "modules")
				addSubmodule(t, filepath.Join(worktree, "deep"), filepath.Join(worktreeModules, "deep"))
				worktreeInner := filepath.Join(worktree, "deep", "inner2")
				addSubmodule(t, worktreeInner, filepath.Join(worktreeModules, "deep", "modules", "inner2"))
				start := filepath.Join(worktreeInner, "src")
				mkdirAll(t, start)

				want := deepTick
				if tc.reachesInner {
					want = innerTick
				}
				assertDiscovers(t, start, want)
			})
		}
	})

	t.Run("it reaches a submodule's .tick/ in the main checkout from the worktree's checkout of it", func(t *testing.T) {
		main := newMainCheckout(t)
		addTickDir(t, main)
		addSubmodule(t, filepath.Join(main, "sub"), filepath.Join(main, ".git", "modules", "sub"))
		submoduleTick := addTickDir(t, filepath.Join(main, "sub"))
		worktree := addLinkedWorktree(t, main, filepath.Join(filepath.Dir(main), "wt"))
		worktreeSubmodule := filepath.Join(worktree, "sub")
		addSubmodule(t, worktreeSubmodule, filepath.Join(main, ".git", "worktrees", "wt", "modules", "sub"))
		addTickDir(t, worktreeSubmodule)
		sub := filepath.Join(worktreeSubmodule, "src")
		mkdirAll(t, sub)

		assertDiscovers(t, sub, submoduleTick)
	})

	t.Run("it maps where it runs into the main checkout, even from inside a repository nested in the worktree", func(t *testing.T) {
		main := newMainCheckout(t)
		addTickDir(t, main)
		subProjectTick := addTickDir(t, filepath.Join(main, "pkg", "x"))
		worktree := addLinkedWorktree(t, main, filepath.Join(filepath.Dir(main), "wt"))
		repo := filepath.Join(worktree, "pkg", "x")
		mkdirAll(t, filepath.Join(repo, ".git"))
		sub := filepath.Join(repo, "src")
		mkdirAll(t, sub)

		assertDiscovers(t, sub, subProjectTick)
	})

	t.Run("it finds the main checkout's .tick/ from a linked worktree inside the main checkout", func(t *testing.T) {
		main := newMainCheckout(t)
		mainTick := addTickDir(t, main)
		worktree := addLinkedWorktree(t, main, filepath.Join(main, ".claude", "worktrees", "agent"))
		addTickDir(t, worktree)

		assertDiscovers(t, worktree, mainTick)
	})

	t.Run("it follows a gitdir relative to the .git file", func(t *testing.T) {
		main := newMainCheckout(t)
		mainTick := addTickDir(t, main)
		worktree := filepath.Join(filepath.Dir(main), "wt")
		addWorktreeGitDir(t, filepath.Join(main, ".git"), "wt", "../..\n")
		writeGitFile(t, worktree, "gitdir: ../main/.git/worktrees/wt\n")
		addTickDir(t, worktree)

		assertDiscovers(t, worktree, mainTick)
	})

	t.Run("it follows a relative gitdir from the worktree's real location when reached through a symlink", func(t *testing.T) {
		root := realTempDir(t)
		main := filepath.Join(root, "code", "main")
		mkdirAll(t, filepath.Join(main, ".git"))
		mainTick := addTickDir(t, main)
		worktree := filepath.Join(root, "far", "wt")
		addWorktreeGitDir(t, filepath.Join(main, ".git"), "wt", "../..\n")
		writeGitFile(t, worktree, "gitdir: ../../code/main/.git/worktrees/wt\n")
		addTickDir(t, worktree)
		mkdirAll(t, filepath.Join(worktree, "sub"))
		link := filepath.Join(root, "wtlink")
		symlink(t, worktree, link)

		assertDiscovers(t, link, mainTick)
		assertDiscovers(t, filepath.Join(link, "sub"), mainTick)
	})

	t.Run("it follows commondir from the gitdir's real location when the gitdir is reached through a symlink", func(t *testing.T) {
		main := newMainCheckout(t)
		mainTick := addTickDir(t, main)
		gitDir := addWorktreeGitDir(t, filepath.Join(main, ".git"), "wt", "../..\n")
		gitDirLink := filepath.Join(filepath.Dir(main), "links", "wtgit")
		mkdirAll(t, filepath.Dir(gitDirLink))
		symlink(t, gitDir, gitDirLink)
		worktree := filepath.Join(filepath.Dir(main), "wt")
		writeGitFile(t, worktree, "gitdir: "+gitDirLink+"\n")
		addTickDir(t, worktree)

		assertDiscovers(t, worktree, mainTick)
	})

	t.Run("it tolerates line endings on the .git and commondir files", func(t *testing.T) {
		endings := map[string]string{
			"crlf":                "\r\n",
			"repeated newlines":   "\n\n",
			"repeated crlf":       "\r\n\r\n",
			"no trailing newline": "",
		}
		for name, ending := range endings {
			t.Run(name, func(t *testing.T) {
				main := newMainCheckout(t)
				mainTick := addTickDir(t, main)
				worktree := filepath.Join(filepath.Dir(main), "wt")
				gitDir := addWorktreeGitDir(t, filepath.Join(main, ".git"), "wt", "../.."+ending)
				writeGitFile(t, worktree, "gitdir: "+gitDir+ending)
				addTickDir(t, worktree)

				assertDiscovers(t, worktree, mainTick)
			})
		}
	})

	t.Run("it uses the linked worktree's own .tick/ when the main checkout has none", func(t *testing.T) {
		main := newMainCheckout(t)
		worktree := addLinkedWorktree(t, main, filepath.Join(filepath.Dir(main), "wt"))
		worktreeTick := addTickDir(t, worktree)
		sub := filepath.Join(worktree, "sub")
		mkdirAll(t, sub)

		assertDiscovers(t, sub, worktreeTick)
	})

	t.Run("it does not accept a .tick/ above the main checkout's root", func(t *testing.T) {
		main := newMainCheckout(t)
		addTickDir(t, filepath.Dir(main))
		worktree := addLinkedWorktree(t, main, filepath.Join(filepath.Dir(main), "wt"))
		worktreeTick := addTickDir(t, worktree)

		assertDiscovers(t, worktree, worktreeTick)
	})

	t.Run("it finds the main checkout's .tick/ from a submodule in a linked worktree", func(t *testing.T) {
		main := newMainCheckout(t)
		mainTick := addTickDir(t, main)
		worktree := addLinkedWorktree(t, main, filepath.Join(filepath.Dir(main), "wt"))
		addTickDir(t, worktree)
		modules := filepath.Join(main, ".git", "worktrees", "wt", "modules")
		submodule := filepath.Join(worktree, "lib")
		addSubmodule(t, submodule, filepath.Join(modules, "lib"))
		nested := filepath.Join(submodule, "vendor", "dep")
		addSubmodule(t, nested, filepath.Join(modules, "lib", "modules", "dep"))
		sub := filepath.Join(submodule, "src")
		mkdirAll(t, sub)

		assertDiscovers(t, sub, mainTick)
		assertDiscovers(t, nested, mainTick)
	})

	t.Run("it reaches the main checkout's .tick/ from below another .git in a linked worktree, unless that repository has its own", func(t *testing.T) {
		tests := []struct {
			name string
			seed func(t *testing.T, main, dir string)
		}{
			{name: "nested repository", seed: func(t *testing.T, _, dir string) { mkdirAll(t, filepath.Join(dir, ".git")) }},
			{name: "malformed .git file", seed: func(t *testing.T, _, dir string) { writeGitFile(t, dir, "not a pointer\n") }},
			{name: "pruned worktree's .git file", seed: func(t *testing.T, main, dir string) {
				writeGitFile(t, dir, "gitdir: "+filepath.Join(main, ".git", "worktrees", "gone")+"\n")
			}},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				main := newMainCheckout(t)
				mainTick := addTickDir(t, main)
				worktree := addLinkedWorktree(t, main, filepath.Join(filepath.Dir(main), "wt"))
				addTickDir(t, worktree)
				repo := filepath.Join(worktree, "vendor", "lib")
				mkdirAll(t, repo)
				tt.seed(t, main, repo)
				sub := filepath.Join(repo, "src")
				mkdirAll(t, sub)

				assertDiscovers(t, sub, mainTick)

				repoTick := addTickDir(t, repo)
				assertDiscovers(t, sub, repoTick)
			})
		}
	})

	t.Run("it finds the nearest .tick/ below a repository nested in a main checkout as before", func(t *testing.T) {
		main := newMainCheckout(t)
		mainTick := addTickDir(t, main)
		repo := filepath.Join(main, "vendor", "lib")
		mkdirAll(t, filepath.Join(repo, ".git"))
		sub := filepath.Join(repo, "src")
		mkdirAll(t, sub)

		assertDiscovers(t, sub, mainTick)

		repoTick := addTickDir(t, repo)
		assertDiscovers(t, sub, repoTick)
	})

	t.Run("it finds a .tick/ above a main checkout that holds none", func(t *testing.T) {
		main := newMainCheckout(t)
		aboveTick := addTickDir(t, filepath.Dir(main))
		sub := filepath.Join(main, "sub")
		mkdirAll(t, sub)

		assertDiscovers(t, sub, aboveTick)
	})

	t.Run("it looks upward from where it runs in a submodule of a main checkout", func(t *testing.T) {
		super := newMainCheckout(t)
		superTick := addTickDir(t, super)
		submodule := filepath.Join(super, "lib")
		addSubmodule(t, submodule, filepath.Join(super, ".git", "modules", "lib"))
		sub := filepath.Join(submodule, "src")
		mkdirAll(t, sub)

		assertDiscovers(t, sub, superTick)

		submoduleTick := addTickDir(t, submodule)
		assertDiscovers(t, sub, submoduleTick)
	})

	t.Run("it looks upward from where it runs under a bare repository", func(t *testing.T) {
		root := realTempDir(t)
		addTickDir(t, root)
		gitDir := addWorktreeGitDir(t, filepath.Join(root, "repo.git"), "wt", "../..\n")
		worktree := filepath.Join(root, "wt")
		writeGitFile(t, worktree, "gitdir: "+gitDir+"\n")
		worktreeTick := addTickDir(t, worktree)

		assertDiscovers(t, worktree, worktreeTick)
	})

	t.Run("it reads core.bare from the config of a common directory named .git", func(t *testing.T) {
		cases := map[string]struct {
			config string
			bare   bool
		}{
			"bare = true":                {config: "[core]\n\tbare = true\n", bare: true},
			"mixed case":                 {config: "[Core]\n\tBare = TRUE\n", bare: true},
			"yes":                        {config: "[core]\n\tbare = yes\n", bare: true},
			"on":                         {config: "[core]\n\tbare = on\n", bare: true},
			"1":                          {config: "[core]\n\tbare=1\n", bare: true},
			"among other settings":       {config: "[core]\n\trepositoryformatversion = 0\n\tbare = true\n[remote \"origin\"]\n\turl = /src\n", bare: true},
			"crlf":                       {config: "[core]\r\n\tbare = true\r\n", bare: true},
			"bare = false":               {config: "[core]\n\tbare = false\n", bare: false},
			"bare outside core":          {config: "[core]\n\tfilemode = true\n[remote \"origin\"]\n\tbare = true\n", bare: false},
			"bare in a core subsection":  {config: "[core \"sub\"]\n\tbare = true\n", bare: false},
			"a later bare = false":       {config: "[core]\n\tbare = true\n\tbare = false\n", bare: false},
			"no config":                  {config: "", bare: false},
			"bare without a value":       {config: "[core]\n\tbare\n", bare: true},
			"inline # comment":           {config: "[core]\n\tbare = true # kept bare\n", bare: true},
			"inline ; comment":           {config: "[core]\n\tbare = true ; kept bare\n", bare: true},
			"commented-out bare":         {config: "[core]\n\t# bare = true\n\t; bare = true\n", bare: false},
			"quoted value":               {config: "[core]\n\tbare = \"true\"\n", bare: true},
			"; inside quotes":            {config: "[core]\n\tbare = \"on;\"\n", bare: false},
			"header with a comment":      {config: "[core] # settings\n\tbare = true\n", bare: true},
			"key on the header line":     {config: "[core] bare = true\n", bare: true},
			"key on another header":      {config: "[remote \"origin\"] bare = true\n", bare: false},
			"unclosed header":            {config: "[core\n\tbare = true\n", bare: false},
			"unclosed header after core": {config: "[core]\n[core\n\tbare = true\n", bare: false},
		}
		for name, tc := range cases {
			t.Run(name, func(t *testing.T) {
				proj := filepath.Join(realTempDir(t), "proj")
				projTick := addTickDir(t, proj)
				commonDir := filepath.Join(proj, ".git")
				gitDir := addWorktreeGitDir(t, commonDir, "main", "../..\n")
				if tc.config != "" {
					writeTestFile(t, filepath.Join(commonDir, "config"), tc.config)
				}
				worktree := filepath.Join(proj, "main")
				writeGitFile(t, worktree, "gitdir: "+gitDir+"\n")
				worktreeTick := addTickDir(t, worktree)

				want := projTick
				if tc.bare {
					want = worktreeTick
				}
				assertDiscovers(t, worktree, want)
			})
		}
	})

	t.Run("it looks upward from where it runs when the git files are malformed", func(t *testing.T) {
		cases := map[string]struct {
			gitFile   string
			commondir string
		}{
			"no gitdir prefix":         {gitFile: "not a pointer\n", commondir: "../..\n"},
			"empty .git file":          {gitFile: "", commondir: "../..\n"},
			"empty gitdir path":        {gitFile: "gitdir: \n", commondir: "../..\n"},
			"gitdir that is missing":   {gitFile: "gitdir: ../nowhere\n", commondir: "../..\n"},
			"empty commondir":          {gitFile: "gitdir: ../main/.git/worktrees/wt\n", commondir: ""},
			"commondir of only a line": {gitFile: "gitdir: ../main/.git/worktrees/wt\n", commondir: "\n"},
		}
		for name, tc := range cases {
			t.Run(name, func(t *testing.T) {
				main := newMainCheckout(t)
				addTickDir(t, main)
				addWorktreeGitDir(t, filepath.Join(main, ".git"), "wt", tc.commondir)
				worktree := filepath.Join(filepath.Dir(main), "wt")
				writeGitFile(t, worktree, tc.gitFile)
				worktreeTick := addTickDir(t, worktree)

				assertDiscovers(t, worktree, worktreeTick)
			})
		}
	})

	t.Run("it finds the nearest .tick/ in a main checkout as before", func(t *testing.T) {
		main := newMainCheckout(t)
		addTickDir(t, main)
		nestedTick := addTickDir(t, filepath.Join(main, "service"))
		sub := filepath.Join(main, "service", "api")
		mkdirAll(t, sub)

		assertDiscovers(t, sub, nestedTick)
	})
}

func TestInitInLinkedWorktree(t *testing.T) {
	t.Run("it refuses in a linked worktree, naming the main checkout, and creates nothing", func(t *testing.T) {
		main := newMainCheckout(t)
		worktree := addLinkedWorktree(t, main, filepath.Join(filepath.Dir(main), "wt"))

		var stdout bytes.Buffer
		err := RunInit(t.Context(), Input{Dir: worktree, Formatter: &PrettyFormatter{}, Stdout: &stdout})
		if err == nil {
			t.Fatal("expected RunInit to refuse in a linked worktree, got nil")
		}
		want := "tick init runs in the repository's main checkout: " + main
		if err.Error() != want {
			t.Errorf("error = %q, want %q", err.Error(), want)
		}
		if _, err := os.Stat(filepath.Join(worktree, ".tick")); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf(".tick/ should not exist in the worktree, stat error = %v", err)
		}
		if _, err := os.Stat(filepath.Join(main, ".tick")); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf(".tick/ should not exist in the main checkout, stat error = %v", err)
		}
		if stdout.String() != "" {
			t.Errorf("stdout should be empty, got %q", stdout.String())
		}
	})

	t.Run("it initializes in a linked worktree under a bare repository", func(t *testing.T) {
		root := realTempDir(t)
		gitDir := addWorktreeGitDir(t, filepath.Join(root, "repo.git"), "wt", "../..\n")
		worktree := filepath.Join(root, "wt")
		writeGitFile(t, worktree, "gitdir: "+gitDir+"\n")

		var stdout bytes.Buffer
		if err := RunInit(t.Context(), Input{Dir: worktree, Formatter: &PrettyFormatter{}, Stdout: &stdout}); err != nil {
			t.Fatalf("RunInit returned error: %v", err)
		}
		if _, err := os.Stat(filepath.Join(worktree, ".tick", "tasks.jsonl")); err != nil {
			t.Errorf("tasks.jsonl should exist in the worktree: %v", err)
		}
	})

	t.Run("it initializes in a linked worktree of a bare repository kept in .git", func(t *testing.T) {
		proj := filepath.Join(realTempDir(t), "proj")
		commonDir := filepath.Join(proj, ".git")
		gitDir := addWorktreeGitDir(t, commonDir, "main", "../..\n")
		writeTestFile(t, filepath.Join(commonDir, "config"), "[core]\n\tbare = true\n")
		worktree := filepath.Join(proj, "main")
		writeGitFile(t, worktree, "gitdir: "+gitDir+"\n")

		var stdout bytes.Buffer
		if err := RunInit(t.Context(), Input{Dir: worktree, Formatter: &PrettyFormatter{}, Stdout: &stdout}); err != nil {
			t.Fatalf("RunInit returned error: %v", err)
		}
		if _, err := os.Stat(filepath.Join(worktree, ".tick", "tasks.jsonl")); err != nil {
			t.Errorf("tasks.jsonl should exist in the worktree: %v", err)
		}
	})

	t.Run("it initializes in a main checkout", func(t *testing.T) {
		main := newMainCheckout(t)

		var stdout bytes.Buffer
		if err := RunInit(t.Context(), Input{Dir: main, Formatter: &PrettyFormatter{}, Stdout: &stdout}); err != nil {
			t.Fatalf("RunInit returned error: %v", err)
		}
		if _, err := os.Stat(filepath.Join(main, ".tick", "tasks.jsonl")); err != nil {
			t.Errorf("tasks.jsonl should exist in the main checkout: %v", err)
		}
	})
}

// assertStderrLine checks that stderr holds want as one whole line.
func assertStderrLine(t *testing.T, stderr, want string) {
	t.Helper()
	if !slices.Contains(strings.Split(stderr, "\n"), want) {
		t.Errorf("stderr should hold the line %q, got %q", want, stderr)
	}
}

func TestVerboseNamesTickDirInUse(t *testing.T) {
	// newWorktreeProject builds a main checkout holding a .tick/ and a linked worktree
	// holding its own, and returns the worktree and the main checkout's .tick/.
	newWorktreeProject := func(t *testing.T) (worktree, mainTick string) {
		t.Helper()
		main := newMainCheckout(t)
		mainTick = addTickDir(t, main)
		worktree = addLinkedWorktree(t, main, filepath.Join(filepath.Dir(main), "wt"))
		addTickDir(t, worktree)
		return worktree, mainTick
	}

	t.Run("it names the main checkout's .tick/ when run from a linked worktree", func(t *testing.T) {
		worktree, mainTick := newWorktreeProject(t)

		_, stderr, exitCode := runTick(t, worktree, "--verbose", "list")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}
		assertStderrLine(t, stderr, "verbose: using "+mainTick)
	})

	t.Run("it names the .tick/ doctor checks", func(t *testing.T) {
		worktree, mainTick := newWorktreeProject(t)
		runTickOK(t, worktree, "list")

		_, stderr, exitCode := runTick(t, worktree, "--verbose", "doctor")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}
		assertStderrLine(t, stderr, "verbose: using "+mainTick)
	})
}

func skipWithoutGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
}

// runGit runs git in dir, isolated from the user's git configuration and from any GIT_
// variables of the process running the tests.
func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	env := slices.DeleteFunc(cmd.Environ(), func(kv string) bool { return strings.HasPrefix(kv, "GIT_") })
	cmd.Env = append(env,
		"GIT_CONFIG_GLOBAL="+os.DevNull,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=tick",
		"GIT_AUTHOR_EMAIL=tick@example.com",
		"GIT_COMMITTER_NAME=tick",
		"GIT_COMMITTER_EMAIL=tick@example.com",
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s failed: %v\n%s", strings.Join(args, " "), err, out)
	}
}

// runTickOK runs tick in dir, fails the test unless it exits 0, and returns its stdout.
func runTickOK(t *testing.T, dir string, args ...string) string {
	t.Helper()
	stdout, stderr, exitCode := runTick(t, dir, args...)
	if exitCode != 0 {
		t.Fatalf("tick %s in %s exit code = %d, want 0; stderr = %q", strings.Join(args, " "), dir, exitCode, stderr)
	}
	return stdout
}

// gitInit makes dir a new git repository.
func gitInit(t *testing.T, dir string) {
	t.Helper()
	mkdirAll(t, dir)
	runGit(t, dir, "init", "--quiet")
}

// newGitProject creates a git repository at main with a committed task list, as
// commitTickList makes it, and returns the task's ID.
func newGitProject(t *testing.T, main string) string {
	t.Helper()
	gitInit(t, main)
	return commitTickList(t, main, "Committed task")
}

// commitTickList initializes tick in dir, inside a git repository, creates one task titled
// title, commits dir's .tick/tasks.jsonl, and returns the task's ID.
func commitTickList(t *testing.T, dir, title string) string {
	t.Helper()
	runTickOK(t, dir, "init")
	id := strings.TrimSpace(runTickOK(t, dir, "--quiet", "create", title))
	runGit(t, dir, "add", ".tick/tasks.jsonl")
	runGit(t, dir, "commit", "--quiet", "-m", "Track tasks")
	return id
}

// assertSharesMainList creates a task from startDir, inside worktree, and checks the main
// checkout then lists it after committedID while the worktree's own tasks.jsonl and
// .tick/ stay as git checked them out.
func assertSharesMainList(t *testing.T, main, worktree, startDir, committedID string) {
	t.Helper()
	worktreeJSONL := filepath.Join(worktree, ".tick", "tasks.jsonl")
	committedCopy := readFileBytes(t, worktreeJSONL)

	sharedID := strings.TrimSpace(runTickOK(t, startDir, "--quiet", "create", "Shared task"))

	want := []string{committedID, sharedID}
	if got := parseQuietIDs(runTickOK(t, main, "--quiet", "list")); !slices.Equal(got, want) {
		t.Errorf("main checkout lists %v, want %v", got, want)
	}
	if got := readFileBytes(t, worktreeJSONL); !bytes.Equal(got, committedCopy) {
		t.Errorf("worktree's tasks.jsonl changed:\ngot  %q\nwant %q", got, committedCopy)
	}
	if _, err := os.Stat(filepath.Join(worktree, ".tick", "cache.db")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("worktree's .tick/ should hold no cache.db, stat error = %v", err)
	}
}

// gitLayout is where a submodule's repository lives.
type gitLayout int

const (
	// inPlace is a repository in the submodule's own .git directory.
	inPlace gitLayout = iota
	// absorbed is a repository in the superproject's .git/modules, the
	// submodule's .git a file pointing there.
	absorbed
)

// requireGitLayout fails the test unless dir's repository has the layout want,
// so a layout git made is the one the test means.
func requireGitLayout(t *testing.T, dir string, want gitLayout) {
	t.Helper()
	entry, err := os.Lstat(filepath.Join(dir, ".git"))
	if err != nil {
		t.Fatalf("failed to stat %s/.git: %v", dir, err)
	}
	if got := entry.IsDir(); got != (want == inPlace) {
		t.Fatalf("%s/.git is a directory = %v, want %v", dir, got, want == inPlace)
	}
}

// newGitWorktree creates a git project at <temp>/main, as newGitProject does, with a
// linked worktree at <temp>/feat, and returns the two roots and the committed task's ID.
func newGitWorktree(t *testing.T) (main, worktree, committedID string) {
	t.Helper()
	main = filepath.Join(realTempDir(t), "main")
	committedID = newGitProject(t, main)
	return main, addGitWorktree(t, main), committedID
}

// addGitWorktree adds a linked worktree of main beside it, at feat, and returns its root.
func addGitWorktree(t *testing.T, main string) string {
	t.Helper()
	worktree := filepath.Join(filepath.Dir(main), "feat")
	runGit(t, main, "worktree", "add", "--quiet", worktree)
	return worktree
}

func TestLinkedWorktreeSharesMainList(t *testing.T) {
	t.Run("it writes a task created in a linked worktree to the main checkout's list", func(t *testing.T) {
		skipWithoutGit(t)
		main, worktree, committedID := newGitWorktree(t)

		assertSharesMainList(t, main, worktree, worktree, committedID)
	})

	t.Run("it writes to the main checkout's list from a plain repository nested in a linked worktree", func(t *testing.T) {
		skipWithoutGit(t)
		main, worktree, committedID := newGitWorktree(t)
		repo := filepath.Join(worktree, "vendor", "lib")
		gitInit(t, repo)

		assertSharesMainList(t, main, worktree, repo, committedID)
	})

	t.Run("it writes to the main checkout's list from below a malformed .git file in a linked worktree", func(t *testing.T) {
		skipWithoutGit(t)
		main, worktree, committedID := newGitWorktree(t)
		odd := filepath.Join(worktree, "odd")
		writeGitFile(t, odd, "not a pointer\n")

		assertSharesMainList(t, main, worktree, odd, committedID)
	})

	t.Run("it passes over the list of a repository nested in the main checkout", func(t *testing.T) {
		skipWithoutGit(t)
		cases := map[string]struct {
			worktreeRepo string // a repository made in the worktree, or empty
			start        string
		}{
			"from a separate clone at the same place":  {worktreeRepo: "vendor/lib", start: "vendor/lib/src"},
			"from a plain directory at the same place": {start: "vendor/lib"},
		}
		for name, tc := range cases {
			t.Run(name, func(t *testing.T) {
				main, worktree, committedID := newGitWorktree(t)
				nested := filepath.Join(main, "vendor", "lib")
				gitInit(t, nested)
				runTickOK(t, nested, "init")
				nestedJSONL := filepath.Join(nested, ".tick", "tasks.jsonl")
				nestedList := readFileBytes(t, nestedJSONL)
				if tc.worktreeRepo != "" {
					gitInit(t, filepath.Join(worktree, filepath.FromSlash(tc.worktreeRepo)))
				}
				start := filepath.Join(worktree, filepath.FromSlash(tc.start))
				mkdirAll(t, start)

				assertSharesMainList(t, main, worktree, start, committedID)
				if got := readFileBytes(t, nestedJSONL); !bytes.Equal(got, nestedList) {
					t.Errorf("nested repository's tasks.jsonl changed:\ngot  %q\nwant %q", got, nestedList)
				}
			})
		}
	})

	t.Run("it writes to a submodule's list in the main checkout from the worktree's checkout of it", func(t *testing.T) {
		skipWithoutGit(t)
		cases := map[string]struct {
			layout     gitLayout
			gitmodules string // rewrites the main checkout's .gitmodules when set
		}{
			"absorbed":                    {layout: absorbed},
			"never absorbed":              {layout: inPlace},
			"never absorbed, quoted path": {layout: inPlace, gitmodules: "[submodule \"sub\"]\n\tpath = \"sub\"\n"},
			"never absorbed, commented":   {layout: inPlace, gitmodules: "# vendored\n[submodule \"sub\"] ; the library\n\tpath = sub # here\n"},
		}
		for name, tc := range cases {
			t.Run(name, func(t *testing.T) {
				root := realTempDir(t)
				lib := filepath.Join(root, "lib")
				gitInit(t, lib)
				libID := commitTickList(t, lib, "Library task")
				main := filepath.Join(root, "main")
				newGitProject(t, main)
				if tc.layout == inPlace {
					runGit(t, main, "clone", "--quiet", lib, "sub")
				}
				runGit(t, main, "-c", "protocol.file.allow=always", "submodule", "add", "--quiet", lib, "sub")
				runGit(t, main, "commit", "--quiet", "-m", "Add sub")
				requireGitLayout(t, filepath.Join(main, "sub"), tc.layout)
				worktree := addGitWorktree(t, main)
				runGit(t, worktree, "-c", "protocol.file.allow=always", "submodule", "update", "--init", "--quiet")
				if tc.gitmodules != "" {
					writeTestFile(t, filepath.Join(main, ".gitmodules"), tc.gitmodules)
				}

				submodule := filepath.Join(worktree, "sub")
				assertSharesMainList(t, filepath.Join(main, "sub"), submodule, submodule, libID)
			})
		}
	})

	t.Run("it writes to the list of a submodule added in place inside a submodule from the worktree", func(t *testing.T) {
		skipWithoutGit(t)
		cases := map[string]gitLayout{
			"inside a submodule in place":  inPlace,
			"inside an absorbed submodule": absorbed,
		}
		for name, deepLayout := range cases {
			t.Run(name, func(t *testing.T) {
				root := realTempDir(t)
				innerSource := filepath.Join(root, "inner")
				gitInit(t, innerSource)
				innerID := commitTickList(t, innerSource, "Inner task")
				deepSource := filepath.Join(root, "deep")
				gitInit(t, deepSource)
				commitTickList(t, deepSource, "Deep task")
				runGit(t, deepSource, "-c", "protocol.file.allow=always", "submodule", "add", "--quiet", innerSource, "inner2")
				runGit(t, deepSource, "commit", "--quiet", "-m", "Add inner2")
				main := filepath.Join(root, "main")
				newGitProject(t, main)
				if deepLayout == inPlace {
					runGit(t, main, "clone", "--quiet", deepSource, "deep")
				}
				runGit(t, main, "-c", "protocol.file.allow=always", "submodule", "add", "--quiet", deepSource, "deep")
				runGit(t, main, "commit", "--quiet", "-m", "Add deep")
				deep := filepath.Join(main, "deep")
				runGit(t, deep, "clone", "--quiet", innerSource, "inner2")
				requireGitLayout(t, deep, deepLayout)
				requireGitLayout(t, filepath.Join(deep, "inner2"), inPlace)
				worktree := addGitWorktree(t, main)
				runGit(t, worktree, "-c", "protocol.file.allow=always", "submodule", "update", "--init", "--recursive", "--quiet")

				worktreeInner := filepath.Join(worktree, "deep", "inner2")
				assertSharesMainList(t, filepath.Join(deep, "inner2"), worktreeInner, worktreeInner, innerID)
			})
		}
	})

	t.Run("it writes to a sub-project's list in the main checkout from the worktree", func(t *testing.T) {
		skipWithoutGit(t)
		main := filepath.Join(realTempDir(t), "main")
		newGitProject(t, main)
		subProject := filepath.Join(main, "pkg")
		mkdirAll(t, subProject)
		subProjectID := commitTickList(t, subProject, "Package task")
		worktree := addGitWorktree(t, main)

		worktreeSubProject := filepath.Join(worktree, "pkg")
		assertSharesMainList(t, subProject, worktreeSubProject, worktreeSubProject, subProjectID)
	})

	t.Run("it keeps the own list of a plain repository nested in a linked worktree", func(t *testing.T) {
		skipWithoutGit(t)
		main, worktree, committedID := newGitWorktree(t)
		repo := filepath.Join(worktree, "vendor", "lib")
		gitInit(t, repo)
		runTickOK(t, repo, "init")

		repoID := strings.TrimSpace(runTickOK(t, repo, "--quiet", "create", "Library task"))

		if got := parseQuietIDs(runTickOK(t, repo, "--quiet", "list")); !slices.Equal(got, []string{repoID}) {
			t.Errorf("nested repository lists %v, want [%s]", got, repoID)
		}
		if got := parseQuietIDs(runTickOK(t, main, "--quiet", "list")); !slices.Equal(got, []string{committedID}) {
			t.Errorf("main checkout lists %v, want [%s]", got, committedID)
		}
	})

	t.Run("it keeps today's lists for a plain repository nested in the main checkout", func(t *testing.T) {
		skipWithoutGit(t)
		main := filepath.Join(realTempDir(t), "main")
		committedID := newGitProject(t, main)
		repo := filepath.Join(main, "vendor", "lib")
		gitInit(t, repo)

		mainID := strings.TrimSpace(runTickOK(t, repo, "--quiet", "create", "Main task"))
		runTickOK(t, repo, "init")
		repoID := strings.TrimSpace(runTickOK(t, repo, "--quiet", "create", "Library task"))

		if got := parseQuietIDs(runTickOK(t, main, "--quiet", "list")); !slices.Equal(got, []string{committedID, mainID}) {
			t.Errorf("main checkout lists %v, want [%s %s]", got, committedID, mainID)
		}
		if got := parseQuietIDs(runTickOK(t, repo, "--quiet", "list")); !slices.Equal(got, []string{repoID}) {
			t.Errorf("nested repository lists %v, want [%s]", got, repoID)
		}
	})

	t.Run("it writes to the main checkout's list through a symlink to a worktree with relative paths", func(t *testing.T) {
		skipWithoutGit(t)
		root := realTempDir(t)
		main := filepath.Join(root, "code", "main")
		committedID := newGitProject(t, main)
		worktree := filepath.Join(root, "far", "wt")
		mkdirAll(t, filepath.Dir(worktree))
		runGit(t, main, "-c", "worktree.useRelativePaths=true", "worktree", "add", "--quiet", worktree)
		gitFile := string(readFileBytes(t, filepath.Join(worktree, ".git")))
		if filepath.IsAbs(strings.TrimSpace(strings.TrimPrefix(gitFile, "gitdir: "))) {
			t.Skip("this git writes absolute worktree paths")
		}
		link := filepath.Join(root, "wtlink")
		symlink(t, worktree, link)

		assertSharesMainList(t, main, worktree, link, committedID)
	})

	t.Run("it gives each worktree of a bare repository kept in .git its own list", func(t *testing.T) {
		skipWithoutGit(t)
		root := realTempDir(t)
		src := filepath.Join(root, "src")
		mkdirAll(t, src)
		runGit(t, src, "init", "--quiet")
		writeTestFile(t, filepath.Join(src, "README"), "src\n")
		runGit(t, src, "add", "README")
		runGit(t, src, "commit", "--quiet", "-m", "Start")
		proj := filepath.Join(root, "proj")
		runGit(t, root, "clone", "--quiet", "--bare", src, filepath.Join(proj, ".git"))
		runGit(t, proj, "worktree", "add", "--quiet", "main")
		runGit(t, proj, "worktree", "add", "--quiet", "feat")

		for _, name := range []string{"main", "feat"} {
			worktree := filepath.Join(proj, name)
			runTickOK(t, worktree, "init")
			assertDiscovers(t, worktree, filepath.Join(worktree, ".tick"))
		}
		if _, err := os.Stat(filepath.Join(proj, ".tick")); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("the bare repository's holder should hold no .tick/, stat error = %v", err)
		}
	})
}
