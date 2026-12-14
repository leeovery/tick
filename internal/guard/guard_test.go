package guard_test

import (
	"go/ast"
	"path/filepath"
	"slices"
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
