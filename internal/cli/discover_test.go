package cli

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// newMainCheckout builds a main checkout at <temp>/main holding a .git directory and
// returns its root. The temp directory above it is free for siblings such as worktrees.
func newMainCheckout(t *testing.T) string {
	t.Helper()
	main := filepath.Join(t.TempDir(), "main")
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

	t.Run("it looks upward from where it runs in a submodule with no commondir", func(t *testing.T) {
		super := newMainCheckout(t)
		superTick := addTickDir(t, super)
		mkdirAll(t, filepath.Join(super, ".git", "modules", "lib"))
		submodule := filepath.Join(super, "lib")
		writeGitFile(t, submodule, "gitdir: ../.git/modules/lib\n")
		sub := filepath.Join(submodule, "src")
		mkdirAll(t, sub)

		assertDiscovers(t, sub, superTick)
	})

	t.Run("it looks upward from where it runs under a bare repository", func(t *testing.T) {
		root := t.TempDir()
		addTickDir(t, root)
		gitDir := addWorktreeGitDir(t, filepath.Join(root, "repo.git"), "wt", "../..\n")
		worktree := filepath.Join(root, "wt")
		writeGitFile(t, worktree, "gitdir: "+gitDir+"\n")
		worktreeTick := addTickDir(t, worktree)

		assertDiscovers(t, worktree, worktreeTick)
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
		err := RunInit(worktree, FormatConfig{}, &PrettyFormatter{}, &stdout)
		if err == nil {
			t.Fatal("expected RunInit to refuse in a linked worktree, got nil")
		}
		want := "tick init runs in the repository's main checkout: " + main
		if err.Error() != want {
			t.Errorf("error = %q, want %q", err.Error(), want)
		}
		if _, err := os.Stat(filepath.Join(worktree, ".tick")); !os.IsNotExist(err) {
			t.Errorf(".tick/ should not exist in the worktree, stat error = %v", err)
		}
		if _, err := os.Stat(filepath.Join(main, ".tick")); !os.IsNotExist(err) {
			t.Errorf(".tick/ should not exist in the main checkout, stat error = %v", err)
		}
		if stdout.String() != "" {
			t.Errorf("stdout should be empty, got %q", stdout.String())
		}
	})

	t.Run("it initializes in a linked worktree under a bare repository", func(t *testing.T) {
		root := t.TempDir()
		gitDir := addWorktreeGitDir(t, filepath.Join(root, "repo.git"), "wt", "../..\n")
		worktree := filepath.Join(root, "wt")
		writeGitFile(t, worktree, "gitdir: "+gitDir+"\n")

		var stdout bytes.Buffer
		if err := RunInit(worktree, FormatConfig{}, &PrettyFormatter{}, &stdout); err != nil {
			t.Fatalf("RunInit returned error: %v", err)
		}
		if _, err := os.Stat(filepath.Join(worktree, ".tick", "tasks.jsonl")); err != nil {
			t.Errorf("tasks.jsonl should exist in the worktree: %v", err)
		}
	})

	t.Run("it initializes in a main checkout", func(t *testing.T) {
		main := newMainCheckout(t)

		var stdout bytes.Buffer
		if err := RunInit(main, FormatConfig{}, &PrettyFormatter{}, &stdout); err != nil {
			t.Fatalf("RunInit returned error: %v", err)
		}
		if _, err := os.Stat(filepath.Join(main, ".tick", "tasks.jsonl")); err != nil {
			t.Errorf("tasks.jsonl should exist in the main checkout: %v", err)
		}
	})
}

func TestVerboseNamesTickDirInUse(t *testing.T) {
	t.Run("it names the main checkout's .tick/ when run from a linked worktree", func(t *testing.T) {
		main := newMainCheckout(t)
		mainTick := addTickDir(t, main)
		worktree := addLinkedWorktree(t, main, filepath.Join(filepath.Dir(main), "wt"))
		addTickDir(t, worktree)

		_, stderr, exitCode := runTick(t, worktree, "--verbose", "list")
		if exitCode != 0 {
			t.Fatalf("exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}
		want := "verbose: using " + mainTick
		if !slices.Contains(strings.Split(stderr, "\n"), want) {
			t.Errorf("stderr should hold the line %q, got %q", want, stderr)
		}
	})
}

// runGit runs git in dir, isolated from the user's git configuration and from any GIT_
// variables of the process running the tests.
func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	env := slices.DeleteFunc(os.Environ(), func(kv string) bool { return strings.HasPrefix(kv, "GIT_") })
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

func TestLinkedWorktreeSharesMainList(t *testing.T) {
	t.Run("it writes a task created in a linked worktree to the main checkout's list", func(t *testing.T) {
		if _, err := exec.LookPath("git"); err != nil {
			t.Skip("git is not installed")
		}

		root := t.TempDir()
		main := filepath.Join(root, "main")
		runGit(t, root, "init", "--quiet", "main")
		if _, stderr, exitCode := runTick(t, main, "init"); exitCode != 0 {
			t.Fatalf("init exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}
		committedOut, stderr, exitCode := runTick(t, main, "--quiet", "create", "Committed task")
		if exitCode != 0 {
			t.Fatalf("create in main exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}
		runGit(t, main, "add", ".tick/tasks.jsonl")
		runGit(t, main, "commit", "--quiet", "-m", "Track tasks")

		worktree := filepath.Join(root, "wt")
		runGit(t, main, "worktree", "add", "--quiet", worktree)
		worktreeJSONL := filepath.Join(worktree, ".tick", "tasks.jsonl")
		committedCopy := readFileBytes(t, worktreeJSONL)

		sharedOut, stderr, exitCode := runTick(t, worktree, "--quiet", "create", "Shared task")
		if exitCode != 0 {
			t.Fatalf("create in worktree exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}

		listOut, stderr, exitCode := runTick(t, main, "--quiet", "list")
		if exitCode != 0 {
			t.Fatalf("list in main exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}
		want := []string{strings.TrimSpace(committedOut), strings.TrimSpace(sharedOut)}
		if got := parseQuietIDs(listOut); !slices.Equal(got, want) {
			t.Errorf("main checkout lists %v, want %v", got, want)
		}

		if got := readFileBytes(t, worktreeJSONL); !bytes.Equal(got, committedCopy) {
			t.Errorf("worktree's tasks.jsonl changed:\ngot  %q\nwant %q", got, committedCopy)
		}
		if _, err := os.Stat(filepath.Join(worktree, ".tick", "cache.db")); !os.IsNotExist(err) {
			t.Errorf("worktree's .tick/ should hold no cache.db, stat error = %v", err)
		}
	})
}
