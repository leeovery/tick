package guard_test

import (
	"go/ast"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/leeovery/tick/internal/guard"
	"github.com/leeovery/tick/internal/testutil"
)

// Every row of a table runs as a subtest, so a failing row names itself and
// runs alone with -run. Syntax alone holds it, reading a table by its name:
// every test's own table is named tests, or cases beside another.
func TestTableRowsRunAsSubtests(t *testing.T) {
	for _, problem := range rowsOutsideRun(t, testutil.FindRepoRoot(t)) {
		t.Error(problem)
	}
}

func TestTheRowGuardFindsWhatItGuardsAgainst(t *testing.T) {
	t.Run("it reports test files with no table, rather than passing over nothing", func(t *testing.T) {
		root := t.TempDir()
		guard.Write(t, root, "go.mod", "module example.com/fixture\n")
		guard.Write(t, root, "order/order_test.go", "package order\n")

		got := rowsOutsideRun(t, root)

		want := []string{"found no table in the test files: the guard reads the wrong directory"}
		if !slices.Equal(got, want) {
			t.Errorf("rowsOutsideRun(no table) = %q, want %q", got, want)
		}
	})

	t.Run("it reports each table whose rows run outside a subtest", func(t *testing.T) {
		root := t.TempDir()
		guard.Write(t, root, "go.mod", "module example.com/fixture\n")
		guard.Write(t, root, "order/order_test.go", `package order

import (
	"os/exec"
	"testing"
)

type era string

var shared *testing.T

func TestTotal(t *testing.T) {
	tests := []struct{ in, want int }{{1, 1}}
	for _, tt := range tests {
		if tt.in != tt.want {
			t.Errorf("Total(%d) = %d, want %d", tt.in, tt.in, tt.want)
		}
	}
}

func TestParse(t *testing.T) {
	cases := []struct{ name string }{{"empty"}}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {})
	}
}

func TestLoad(t *testing.T) {
	tests := []struct{ name string }{{"empty"}}
	for _, tt := range tests {
		forEachEra(t, tt.name, func(t *testing.T, e era) {})
	}
}

func TestSum(t *testing.T) {
	tests := []struct{ name string }{{"empty"}}
	for _, tt := range tests {
		forAll[int](t, tt.name, []int{1, 2}, func(t *testing.T, v int) {})
	}
}

func TestHelp(t *testing.T) {
	tests := []struct{ args []string }{{[]string{"help"}}}
	for _, tt := range tests {
		shop(t, tt.args...)
	}
}

func TestShared(t *testing.T) {
	tests := []struct{ name string }{{"empty"}}
	for _, tt := range tests {
		viaShared(tt.name, func(t *testing.T) {})
	}
}

func TestExec(t *testing.T) {
	tests := []struct{ args []string }{{[]string{"help"}}}
	for _, tt := range tests {
		if err := exec.Command("shop", tt.args...).Run(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestEntry(t *testing.T) {
	tests := []struct{ args []string }{{[]string{"help"}}}
	for _, tt := range tests {
		if err := cli.Run(tt.args); err != nil {
			t.Fatal(err)
		}
	}
}

func TestFake(t *testing.T) {
	tests := []struct{ name string }{{"git"}}
	for _, tt := range tests {
		f := &fakeRunner{}
		if err := f.Run(tt.name); err != nil {
			t.Fatal(err)
		}
	}
}

// forEachEra runs a row as a subtest named for it, each era a subtest inside.
func forEachEra(t *testing.T, name string, row func(t *testing.T, e era)) {
	t.Run(name, func(t *testing.T) {
		for _, e := range []era{"old", "new"} {
			t.Run(string(e), func(t *testing.T) { row(t, e) })
		}
	})
}

// forAll runs a row as a subtest named for it, each value a subtest inside.
func forAll[V any](t *testing.T, name string, vs []V, row func(t *testing.T, v V)) {
	t.Run(name, func(t *testing.T) {
		for _, v := range vs {
			t.Run("", func(t *testing.T) { row(t, v) })
		}
	})
}

// shop runs the binary: its Run is exec's, so it runs no subtest.
func shop(t *testing.T, args ...string) {
	if err := exec.Command("shop", args...).Run(); err != nil {
		t.Fatal(err)
	}
}

// viaShared calls Run on a *testing.T it didn't take, so it's no runner.
func viaShared(name string, row func(t *testing.T)) {
	shared.Run(name, row)
}

// app is a command line's entry point, as a CLI's own package has one.
type app struct{}

func (app) Run(args []string) error { return nil }

var cli app

// fakeRunner stands in for the program a test runs.
type fakeRunner struct{ ran []string }

func (f *fakeRunner) Run(name string) error {
	f.ran = append(f.ran, name)
	return nil
}

// checkTotals is a test's body in a package-level function literal.
var checkTotals = func(t *testing.T) {
	tests := []struct{ in, want int }{{1, 1}}
	for _, tt := range tests {
		if tt.in != tt.want {
			t.Errorf("Total(%d) = %d, want %d", tt.in, tt.in, tt.want)
		}
	}
}

func TestInline(t *testing.T) {
	for _, tt := range []struct{ in, want int }{{1, 1}} {
		if tt.in != tt.want {
			t.Errorf("Total(%d) = %d, want %d", tt.in, tt.in, tt.want)
		}
	}
	for _, tt := range []struct{ name string }{{"empty"}} {
		t.Run(tt.name, func(t *testing.T) {})
	}
	for _, n := range []int{1, 2} {
		_ = n
	}
}
	`)
		want := []string{
			"order/order_test.go:14: a table's rows run outside t.Run: run each as t.Run(tt.name, …)",
			"order/order_test.go:44: a table's rows run outside t.Run: run each as t.Run(tt.name, …)",
			"order/order_test.go:51: a table's rows run outside t.Run: run each as t.Run(tt.name, …)",
			"order/order_test.go:58: a table's rows run outside t.Run: run each as t.Run(tt.name, …)",
			"order/order_test.go:67: a table's rows run outside t.Run: run each as t.Run(tt.name, …)",
			"order/order_test.go:76: a table's rows run outside t.Run: run each as t.Run(tt.name, …)",
			"order/order_test.go:132: a table's rows run outside t.Run: run each as t.Run(tt.name, …)",
			"order/order_test.go:140: a table's rows run outside t.Run: run each as t.Run(tt.name, …)",
		}
		if got := rowsOutsideRun(t, root); !slices.Equal(got, want) {
			t.Errorf("rowsOutsideRun(fixture) = %q, want %q", got, want)
		}
	})
}

// rowsOutsideRun are the loops in the test files under root that range over a
// table, a variable named tests or cases or a slice of structs written in
// place, running neither a subtest of their own nor one of their package's
// runners in their body, or a problem of its own when it finds no table at
// all. Each function is read with its own testing parameters: a FuncDecl, or
// a function literal outside one, as a package-level var's.
func rowsOutsideRun(t *testing.T, root string) []string {
	t.Helper()
	var testFiles []guard.File
	for _, f := range guard.Files(t, root) {
		if f.IsTest() {
			testFiles = append(testFiles, f)
		}
	}
	runs := runners(testFiles)
	tables := 0
	var problems []string
	for _, f := range testFiles {
		for _, d := range f.AST.Decls {
			for _, fn := range functionsIn(d) {
				tees := testingParamsIn(fn)
				ast.Inspect(fn.body, func(n ast.Node) bool {
					loop, ok := n.(*ast.RangeStmt)
					if !ok || !isTable(loop.X) {
						return true
					}
					tables++
					if !runsSubtests(loop.Body, tees, runs[packageOf(f)]) {
						problems = append(problems, f.At(loop.Pos())+": a table's rows run outside t.Run: run each as t.Run(tt.name, …)")
					}
					return true
				})
			}
		}
	}
	if tables == 0 {
		return []string{"found no table in the test files: the guard reads the wrong directory"}
	}
	return problems
}

// function is a function's type and body, a FuncDecl's or a literal's.
type function struct {
	typ  *ast.FuncType
	body *ast.BlockStmt
}

// functionsIn are d's functions: a FuncDecl with a body, else each outermost
// function literal in d, whose own literals are read inside it.
func functionsIn(d ast.Decl) []function {
	if fn, ok := d.(*ast.FuncDecl); ok {
		if fn.Body == nil {
			return nil
		}
		return []function{{fn.Type, fn.Body}}
	}
	var fns []function
	ast.Inspect(d, func(n ast.Node) bool {
		lit, ok := n.(*ast.FuncLit)
		if ok {
			fns = append(fns, function{lit.Type, lit.Body})
		}
		return !ok
	})
	return fns
}

// isTable reports whether x is a table: a variable named tests or cases, or
// a slice of structs written in place.
func isTable(x ast.Expr) bool {
	switch x := x.(type) {
	case *ast.Ident:
		return x.Name == "tests" || x.Name == "cases"
	case *ast.CompositeLit:
		slice, ok := x.Type.(*ast.ArrayType)
		if !ok {
			return false
		}
		_, ok = slice.Elt.(*ast.StructType)
		return ok
	}
	return false
}

// runsSubtests reports whether body calls Run on one of the testing
// parameters named, or calls one of the runners named.
func runsSubtests(body *ast.BlockStmt, tees, runners []string) bool {
	return slices.ContainsFunc(tees, func(name string) bool { return callsRunOn(body, name) }) ||
		callsRunner(body, runners)
}

// packageOf is f's package, by its directory and its name, so a package
// and its _test package in one directory don't lend each other runners.
func packageOf(f guard.File) string {
	return path.Dir(f.Path) + ":" + f.AST.Name.Name
}

// runners are, by package, the functions of the test files that take a
// *testing.T or *testing.B and call Run on it: a row handed to one runs as a
// subtest. A Test, Benchmark or Fuzz function is none.
func runners(testFiles []guard.File) map[string][]string {
	found := map[string][]string{}
	for _, f := range testFiles {
		for _, d := range f.AST.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || fn.Body == nil || isTestFunc(fn.Name.Name) {
				continue
			}
			if slices.ContainsFunc(testingParams(fn.Type), func(name string) bool { return callsRunOn(fn.Body, name) }) {
				found[packageOf(f)] = append(found[packageOf(f)], fn.Name.Name)
			}
		}
	}
	return found
}

func isTestFunc(name string) bool {
	return strings.HasPrefix(name, "Test") || strings.HasPrefix(name, "Benchmark") || strings.HasPrefix(name, "Fuzz")
}

// testingParamsIn are the names of the *testing.T and *testing.B parameters
// of fn and of every function literal in it.
func testingParamsIn(fn function) []string {
	names := testingParams(fn.typ)
	ast.Inspect(fn.body, func(n ast.Node) bool {
		if lit, ok := n.(*ast.FuncLit); ok {
			names = append(names, testingParams(lit.Type)...)
		}
		return true
	})
	return names
}

// testingParams are the names of a function's *testing.T and *testing.B
// parameters.
func testingParams(fn *ast.FuncType) []string {
	var names []string
	for _, field := range fn.Params.List {
		star, ok := field.Type.(*ast.StarExpr)
		if !ok {
			continue
		}
		sel, ok := star.X.(*ast.SelectorExpr)
		if !ok || (sel.Sel.Name != "T" && sel.Sel.Name != "B") {
			continue
		}
		if pkg, ok := sel.X.(*ast.Ident); !ok || pkg.Name != "testing" {
			continue
		}
		for _, n := range field.Names {
			names = append(names, n.Name)
		}
	}
	return names
}

// callsRunOn reports whether body calls Run on the variable named.
func callsRunOn(body *ast.BlockStmt, name string) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Run" {
				if id, ok := sel.X.(*ast.Ident); ok && id.Name == name {
					found = true
				}
			}
		}
		return !found
	})
	return found
}

// callsRunner reports whether body calls one of the runners named, a
// generic one instantiated explicitly (forAll[int](…)) among them.
func callsRunner(body *ast.BlockStmt, names []string) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok {
			fun := call.Fun
			switch x := fun.(type) {
			case *ast.IndexExpr:
				fun = x.X
			case *ast.IndexListExpr:
				fun = x.X
			}
			if id, ok := fun.(*ast.Ident); ok && slices.Contains(names, id.Name) {
				found = true
			}
		}
		return !found
	})
	return found
}
