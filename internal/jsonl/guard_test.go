package jsonl_test

import (
	"go/ast"
	"slices"
	"testing"

	"github.com/leeovery/tick/internal/guard"
	"github.com/leeovery/tick/internal/testutil"
)

// A bufio.Scanner refuses a line longer than its buffer, so tasks.jsonl is
// read through Lines, which has no ceiling. Syntax can't tell what a scanner
// reads, so no file of the module, tests included, uses one.
func TestNoFileReadsLinesWithABufioScanner(t *testing.T) {
	for _, problem := range scannerUses(t, testutil.FindRepoRoot(t)) {
		t.Error(problem)
	}
}

func TestTheScannerGuardFindsWhatItGuardsAgainst(t *testing.T) {
	t.Run("it reports a directory with no Go file, rather than passing over nothing", func(t *testing.T) {
		root := t.TempDir()
		guard.Write(t, root, "go.mod", "module example.com/fixture\n")

		got := scannerUses(t, root)

		want := []string{"read no Go file: the guard reads the wrong directory"}
		if !slices.Equal(got, want) {
			t.Errorf("scannerUses(empty) = %q, want %q", got, want)
		}
	})

	t.Run("it reports each use of a bufio.Scanner, under any import name, tests included", func(t *testing.T) {
		root := t.TempDir()
		guard.Write(t, root, "go.mod", "module example.com/fixture\n")
		guard.Write(t, root, "store/load.go", `package store

import (
	"bufio"
	"io"
)

func Load(r io.Reader) *bufio.Scanner {
	return bufio.NewScanner(r)
}

func Read(r io.Reader) *bufio.Reader {
	return bufio.NewReader(r)
}
`)
		guard.Write(t, root, "store/load_test.go", `package store

import (
	buf "bufio"
	"strings"
)

var s = buf.NewScanner(strings.NewReader(""))
`)
		guard.Write(t, root, "store/scanner.go", `package store

type Scanner struct{}

func NewScanner() Scanner { return Scanner{} }
`)

		got := scannerUses(t, root)

		want := []string{
			"store/load.go:8: uses bufio.Scanner: read tasks.jsonl's lines through jsonl.Lines",
			"store/load.go:9: uses bufio.NewScanner: read tasks.jsonl's lines through jsonl.Lines",
			"store/load_test.go:8: uses bufio.NewScanner: read tasks.jsonl's lines through jsonl.Lines",
		}
		if !slices.Equal(got, want) {
			t.Errorf("scannerUses(fixture) = %q, want %q", got, want)
		}
	})
}

// scannerUses are the places the files under root name bufio's Scanner or
// NewScanner, through whatever name each file imports bufio by.
func scannerUses(t *testing.T, root string) []string {
	t.Helper()
	files := guard.Files(t, root)
	if len(files) == 0 {
		return []string{"read no Go file: the guard reads the wrong directory"}
	}
	var problems []string
	for _, f := range files {
		bufio := f.ImportName("bufio")
		ast.Inspect(f.AST, func(n ast.Node) bool {
			expr, ok := n.(ast.Expr)
			if !ok {
				return true
			}
			for _, name := range []string{"Scanner", "NewScanner"} {
				if guard.IsSelector(expr, bufio, name) {
					problems = append(problems, f.At(expr.Pos())+": uses bufio."+name+": read tasks.jsonl's lines through jsonl.Lines")
				}
			}
			return true
		})
	}
	return problems
}
