// Package guard reads the module's own source for the tests that hold its
// rules. Only tests import it.
package guard

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// File is one of the module's Go files, parsed.
type File struct {
	Path string // from the module's root, with slashes
	Fset *token.FileSet
	AST  *ast.File
}

// At is where pos is in the file, as "internal/cli/app.go:42".
func (f File) At(pos token.Pos) string {
	return fmt.Sprintf("%s:%d", f.Path, f.Fset.Position(pos).Line)
}

// IsTest reports whether the file is a test file.
func (f File) IsTest() bool {
	return strings.HasSuffix(f.Path, "_test.go")
}

// ImportName is the name the file refers to the package at importPath by, or
// "" where the file doesn't import it.
func (f File) ImportName(importPath string) string {
	for _, spec := range f.AST.Imports {
		if p, err := strconv.Unquote(spec.Path.Value); err != nil || p != importPath {
			continue
		}
		if spec.Name != nil {
			return spec.Name.Name
		}
		return importPath[strings.LastIndex(importPath, "/")+1:]
	}
	return ""
}

// Files parses every Go file under root, tests included, but those under
// testdata, vendor, or a directory whose name starts with "." or "_". The root
// itself is read whatever its name: a checkout can sit inside a hidden
// directory.
func Files(tb testing.TB, root string) []File {
	tb.Helper()
	fset := token.NewFileSet()
	var files []File
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir() && p != root && skipped(d.Name()):
			return filepath.SkipDir
		case d.IsDir() || !strings.HasSuffix(p, ".go"):
			return nil
		}
		f, err := parse(fset, root, p)
		files = append(files, f)
		return err
	})
	if err != nil {
		tb.Fatal(err)
	}
	return files
}

// Write writes content to the file name, a path with slashes under root,
// making its directories: a fixture module for a test that proves a guard fails.
func Write(tb testing.TB, root, name, content string) {
	tb.Helper()
	p := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		tb.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		tb.Fatal(err)
	}
}

func skipped(dir string) bool {
	return dir == "testdata" || dir == "vendor" || strings.HasPrefix(dir, ".") || strings.HasPrefix(dir, "_")
}

// FuncName names the function decl declares, a method after its receiver's
// type, as "Task.UnmarshalJSON": "" for any other declaration.
func FuncName(decl ast.Decl) string {
	fn, ok := decl.(*ast.FuncDecl)
	if !ok {
		return ""
	}
	if fn.Recv == nil {
		return fn.Name.Name
	}
	recv := fn.Recv.List[0].Type
	if star, ok := recv.(*ast.StarExpr); ok {
		recv = star.X
	}
	if ident, ok := recv.(*ast.Ident); ok {
		return ident.Name + "." + fn.Name.Name
	}
	return fn.Name.Name
}

// IsSelector reports whether expr is pkg.name, pkg being the name a file
// refers to a package by. An empty pkg, a package the file doesn't import,
// matches nothing.
func IsSelector(expr ast.Expr, pkg, name string) bool {
	sel, ok := expr.(*ast.SelectorExpr)
	if !ok || pkg == "" || sel.Sel.Name != name {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	return ok && id.Name == pkg
}

// parse parses the Go file at p, under root.
func parse(fset *token.FileSet, root, p string) (File, error) {
	parsed, err := parser.ParseFile(fset, p, nil, parser.SkipObjectResolution)
	if err != nil {
		return File{}, err
	}
	rel, err := filepath.Rel(root, p)
	return File{Path: filepath.ToSlash(rel), Fset: fset, AST: parsed}, err
}

// Package is one of the module's packages, type-checked from the non-test
// files its build holds.
type Package struct {
	Path  string // its import path
	Files []File
	Types *types.Package
	Info  *types.Info
}

// Packages type-checks each package of the module under root, in import path
// order, from the files `go list` says its build holds, so a file another
// platform or build tag keeps is never read. Imports, the module's own
// included, come from the export data `go list -export` builds, so the go
// command must be on PATH: checking them from source would check
// modernc.org/sqlite's generated C on every run.
func Packages(tb testing.TB, root string) []Package {
	tb.Helper()
	listed := list(tb, root)
	// go list names a directory from its working directory, root, which may
	// run through a symlink (macOS's temp directory does): each file is named
	// relative to root with every symlink resolved on both sides.
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		tb.Fatal(err)
	}
	fset := token.NewFileSet()
	conf := types.Config{Importer: importer.ForCompiler(fset, "gc", listed.export)}
	var pkgs []Package
	for _, lp := range listed.module {
		pkg := Package{Path: lp.importPath, Info: &types.Info{
			Types:      make(map[ast.Expr]types.TypeAndValue),
			Uses:       make(map[*ast.Ident]types.Object),
			Selections: make(map[*ast.SelectorExpr]*types.Selection),
		}}
		syntax := make([]*ast.File, len(lp.goFiles))
		for i, name := range lp.goFiles {
			p, err := filepath.EvalSymlinks(filepath.Join(lp.dir, name))
			if err != nil {
				tb.Fatal(err)
			}
			f, err := parse(fset, realRoot, p)
			if err != nil {
				tb.Fatal(err)
			}
			pkg.Files = append(pkg.Files, f)
			syntax[i] = f.AST
		}
		if pkg.Types, err = conf.Check(pkg.Path, fset, syntax, pkg.Info); err != nil {
			tb.Fatalf("type-checking %s: %v", pkg.Path, err)
		}
		pkgs = append(pkgs, pkg)
	}
	return pkgs
}

// listedPackage is one of the module's packages as go list gives it.
type listedPackage struct {
	importPath, dir string
	goFiles         []string
}

// listing is what go list says of the module under root: its own packages
// with files to build, and a way to open the export data of every package
// they import.
type listing struct {
	module []listedPackage
	export func(importPath string) (io.ReadCloser, error)
}

// list runs go list over the module under root.
func list(tb testing.TB, root string) listing {
	tb.Helper()
	const format = "{{.ImportPath}}\t{{.Export}}\t{{if .Module}}{{.Module.Main}}{{end}}\t{{.Dir}}\t{{join .GoFiles \"\\t\"}}"
	var stderr bytes.Buffer
	cmd := exec.CommandContext(tb.Context(), "go", "list", "-export", "-deps", "-f", format, "./...")
	cmd.Dir = root
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		tb.Fatalf("go list -export in %s: %v\n%s", root, err, stderr.Bytes())
	}
	var l listing
	exports := make(map[string]string)
	for line := range strings.Lines(string(out)) {
		fields := strings.Split(strings.TrimSuffix(line, "\n"), "\t")
		exports[fields[0]] = fields[1]
		if fields[2] == "true" && len(fields) > 4 && fields[4] != "" {
			l.module = append(l.module, listedPackage{importPath: fields[0], dir: fields[3], goFiles: fields[4:]})
		}
	}
	slices.SortFunc(l.module, func(a, b listedPackage) int { return strings.Compare(a.importPath, b.importPath) })
	l.export = func(importPath string) (io.ReadCloser, error) {
		file, ok := exports[importPath]
		if !ok || file == "" {
			return nil, fmt.Errorf("no export data for %s", importPath)
		}
		return os.Open(file)
	}
	return l
}

// Allowance is the breaches a guard lets stand, each as "path:function".
type Allowance map[string]bool

// Allow is an allowance of entries.
func Allow(entries ...string) Allowance {
	a := make(Allowance)
	for _, e := range entries {
		a[e] = false
	}
	return a
}

// Covers reports whether a breach in function fn of the file at path is
// allowed, and marks its entry as still needed.
func (a Allowance) Covers(path, fn string) bool {
	key := path + ":" + fn
	if _, ok := a[key]; !ok {
		return false
	}
	a[key] = true
	return true
}

// Stale are the entries no breach needed, in order. Each is to be deleted, so
// the allowance only shrinks.
func (a Allowance) Stale() []string {
	var stale []string
	for _, e := range slices.Sorted(maps.Keys(a)) {
		if !a[e] {
			stale = append(stale, e+": breaks the rule no more; delete it from the allowance")
		}
	}
	return stale
}
