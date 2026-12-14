package guard_test

import (
	"fmt"
	"go/ast"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/leeovery/tick/internal/guard"
)

func TestFiles(t *testing.T) {
	t.Run("it reads every Go file but those under testdata, vendor, and dot or underscore directories", func(t *testing.T) {
		root := t.TempDir()
		for _, name := range []string{
			"main.go",
			"internal/a/a.go",
			"internal/a/a_test.go",
			"internal/a/notes.txt",
			"internal/a/testdata/fixture.go",
			"vendor/v/v.go",
			".claude/c.go",
			"_old/o.go",
		} {
			guard.Write(t, root, name, "package x\n")
		}

		var got []string
		for _, f := range guard.Files(t, root) {
			got = append(got, f.Path)
		}

		want := []string{"internal/a/a.go", "internal/a/a_test.go", "main.go"}
		if !slices.Equal(got, want) {
			t.Errorf("Files(%s) = %q, want %q", root, got, want)
		}
	})

	t.Run("it reads a root that sits inside a hidden directory", func(t *testing.T) {
		root := filepath.Join(t.TempDir(), ".worktrees", "_agent")
		guard.Write(t, root, "main.go", "package main\n")

		files := guard.Files(t, root)

		if len(files) != 1 || files[0].Path != "main.go" {
			t.Errorf("Files(%s) = %d files, want main.go alone", root, len(files))
		}
	})
}

func TestFileImportName(t *testing.T) {
	root := t.TempDir()
	guard.Write(t, root, "a.go", "package a\n\nimport (\n\t\"bufio\"\n\tstr \"strings\"\n)\n")
	f := guard.Files(t, root)[0]

	tests := []struct {
		name, path, want string
	}{
		{"it names an import by its last element", "bufio", "bufio"},
		{"it names an aliased import by its alias", "strings", "str"},
		{"it names an import the file lacks with nothing", "os", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := f.ImportName(tt.path); got != tt.want {
				t.Errorf("ImportName(%q) = %q, want %q", tt.path, got, tt.want)
			}
		})
	}
}

func TestFuncName(t *testing.T) {
	root := t.TempDir()
	guard.Write(t, root, "a.go", "package a\n\ntype T struct{}\n\nvar v int\n\nfunc F() {}\n\nfunc (T) M() {}\n\nfunc (*T) P() {}\n")
	f := guard.Files(t, root)[0]

	var got []string
	for _, decl := range f.AST.Decls {
		got = append(got, guard.FuncName(decl))
	}

	want := []string{"", "", "F", "T.M", "T.P"}
	if !slices.Equal(got, want) {
		t.Errorf("FuncName over each declaration = %q, want %q", got, want)
	}
}

func TestIsSelector(t *testing.T) {
	expr := &ast.SelectorExpr{X: ast.NewIdent("bufio"), Sel: ast.NewIdent("NewScanner")}

	tests := []struct {
		name       string
		expr       ast.Expr
		pkg, ident string
		want       bool
	}{
		{"it matches the package and the name", expr, "bufio", "NewScanner", true},
		{"it misses another name", expr, "bufio", "NewReader", false},
		{"it misses another package", expr, "b", "NewScanner", false},
		{"it misses a package the file doesn't import", expr, "", "NewScanner", false},
		{"it misses a bare identifier", ast.NewIdent("NewScanner"), "bufio", "NewScanner", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := guard.IsSelector(tt.expr, tt.pkg, tt.ident); got != tt.want {
				t.Errorf("IsSelector(expr, %q, %q) = %t, want %t", tt.pkg, tt.ident, got, tt.want)
			}
		})
	}
}

func TestAllowance(t *testing.T) {
	t.Run("it covers a breach in an entry, and calls stale each entry no breach needed", func(t *testing.T) {
		allow := guard.Allow("a.go:F", "b.go:G", "c.go:H")

		covered := []bool{allow.Covers("a.go", "F"), allow.Covers("a.go", "Other"), allow.Covers("c.go", "H")}

		if want := []bool{true, false, true}; !slices.Equal(covered, want) {
			t.Errorf("Covers(a.go F, a.go Other, c.go H) = %v, want %v", covered, want)
		}
		want := []string{"b.go:G: breaks the rule no more; delete it from the allowance"}
		if got := allow.Stale(); !slices.Equal(got, want) {
			t.Errorf("Stale() = %q, want %q", got, want)
		}
	})
}

func TestPackages(t *testing.T) {
	t.Run("it type-checks the files each package's build holds, and no other", func(t *testing.T) {
		root := t.TempDir()
		guard.Write(t, root, "go.mod", "module example.com/fixture\n")
		guard.Write(t, root, "a/a.go", "package a\n\nimport \"example.com/fixture/b\"\n\nvar N = b.N\n")
		guard.Write(t, root, "a/a_windows.go", "package a\n\nvar N = \"clashes\"\n")
		guard.Write(t, root, "a/a_tagged.go", "//go:build never\n\npackage a\n\nvar N = 2\n")
		guard.Write(t, root, "a/a_test.go", "package a\n\nvar N = 3\n")
		guard.Write(t, root, "b/b.go", "package b\n\nconst N = 1\n")

		var got []string
		for _, pkg := range guard.Packages(t, root) {
			for _, f := range pkg.Files {
				got = append(got, pkg.Path+" "+f.Path+" "+pkg.Types.Name())
			}
		}

		want := []string{"example.com/fixture/a a/a.go a", "example.com/fixture/b b/b.go b"}
		if !slices.Equal(got, want) {
			t.Errorf("Packages(fixture) = %q, want %q", got, want)
		}
	})

	t.Run("it names each file from the root it was given when that root runs through a symlink", func(t *testing.T) {
		real := t.TempDir()
		guard.Write(t, real, "go.mod", "module example.com/fixture\n")
		guard.Write(t, real, "a/a.go", "package a\n")
		root := filepath.Join(t.TempDir(), "link")
		if err := os.Symlink(real, root); err != nil {
			t.Fatal(err)
		}

		var got []string
		for _, pkg := range guard.Packages(t, root) {
			for _, f := range pkg.Files {
				got = append(got, f.Path)
			}
		}

		if want := []string{"a/a.go"}; !slices.Equal(got, want) {
			t.Errorf("Packages(fixture through a symlink) file paths = %q, want %q", got, want)
		}
	})

	t.Run("it fails with go list's own words when go list fails", func(t *testing.T) {
		root := t.TempDir()
		guard.Write(t, root, "go.mod", "module example.com/fixture\n")
		guard.Write(t, root, "a/a.go", "package a\n\nimport _ \"example.com/fixture/missing\"\n")

		got := packagesFatal(t, root)

		if !strings.HasPrefix(got, "go list -export in "+root) || !strings.Contains(got, "example.com/fixture/missing") {
			t.Errorf("Packages(missing import) failed with %q, want go list's stderr naming the missing package", got)
		}
	})
}

// fatalTB records the message a helper fails with, and stops it there as
// t.Fatal would.
type fatalTB struct {
	testing.TB
	msg string
}

func (f *fatalTB) Fatal(args ...any) {
	f.msg = fmt.Sprint(args...)
	runtime.Goexit()
}

func (f *fatalTB) Fatalf(format string, args ...any) {
	f.msg = fmt.Sprintf(format, args...)
	runtime.Goexit()
}

// packagesFatal runs guard.Packages over root and returns the message it
// fails with, "" when it doesn't.
func packagesFatal(t *testing.T, root string) string {
	t.Helper()
	tb := &fatalTB{TB: t}
	done := make(chan struct{})
	go func() {
		defer close(done)
		guard.Packages(tb, root)
	}()
	<-done
	return tb.msg
}
