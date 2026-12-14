// Package guard reads the module's own source for the tests that hold its
// rules. Only tests import it.
package guard

import (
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
	"path"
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
		parsed, err := parser.ParseFile(fset, p, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		files = append(files, File{Path: filepath.ToSlash(rel), Fset: fset, AST: parsed})
		return nil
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

// Package is one of the module's packages, type-checked from its non-test
// files.
type Package struct {
	Path  string // its import path
	Files []File
	Info  *types.Info
}

// Packages type-checks each package of the module under root from its
// non-test files. Imports, the module's own included, come from the export
// data `go list -export` builds, so the go command must be on PATH: checking
// them from source would check modernc.org/sqlite's generated C on every run.
func Packages(tb testing.TB, root string) []Package {
	tb.Helper()
	files := Files(tb, root)
	byDir := make(map[string][]File)
	for _, f := range files {
		if !f.IsTest() {
			byDir[path.Dir(f.Path)] = append(byDir[path.Dir(f.Path)], f)
		}
	}
	if len(byDir) == 0 {
		return nil
	}
	fset := files[0].Fset
	conf := types.Config{Importer: importer.ForCompiler(fset, "gc", exportData(tb, root))}
	module := modulePath(tb, root)
	var pkgs []Package
	for _, dir := range slices.Sorted(maps.Keys(byDir)) {
		pkg := Package{Path: path.Join(module, dir), Files: byDir[dir], Info: &types.Info{Selections: make(map[*ast.SelectorExpr]*types.Selection)}}
		syntax := make([]*ast.File, len(pkg.Files))
		for i, f := range pkg.Files {
			syntax[i] = f.AST
		}
		if _, err := conf.Check(pkg.Path, fset, syntax, pkg.Info); err != nil {
			tb.Fatalf("type-checking %s: %v", pkg.Path, err)
		}
		pkgs = append(pkgs, pkg)
	}
	return pkgs
}

// exportData opens the export data of each package the module under root
// imports, by import path, for the gc importer.
func exportData(tb testing.TB, root string) func(string) (io.ReadCloser, error) {
	tb.Helper()
	cmd := exec.CommandContext(tb.Context(), "go", "list", "-export", "-deps", "-f", "{{.ImportPath}}\t{{.Export}}", "./...")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		tb.Fatalf("go list -export in %s: %v", root, err)
	}
	files := make(map[string]string)
	for line := range strings.Lines(string(out)) {
		if importPath, file, ok := strings.Cut(strings.TrimSpace(line), "\t"); ok {
			files[importPath] = file
		}
	}
	return func(importPath string) (io.ReadCloser, error) {
		file, ok := files[importPath]
		if !ok {
			return nil, fmt.Errorf("no export data for %s", importPath)
		}
		return os.Open(file)
	}
}

// modulePath is the path go.mod under root names its module by.
func modulePath(tb testing.TB, root string) string {
	tb.Helper()
	data, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		tb.Fatal(err)
	}
	for line := range strings.Lines(string(data)) {
		if module, ok := strings.CutPrefix(strings.TrimSpace(line), "module "); ok {
			return strings.Trim(strings.TrimSpace(module), `"`)
		}
	}
	tb.Fatalf("no module line in %s/go.mod", root)
	return ""
}
