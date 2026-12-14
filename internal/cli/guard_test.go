package cli_test

import (
	"go/ast"
	"go/token"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/leeovery/tick/internal/guard"
	"github.com/leeovery/tick/internal/testutil"
)

func TestEveryHandlerTakesAContextAndInputAndReturnsAnError(t *testing.T) {
	for _, problem := range handlerBreaches(t, testutil.FindRepoRoot(t)) {
		t.Error(problem)
	}
}

func TestTheHandlerGuardFindsWhatItGuardsAgainst(t *testing.T) {
	t.Run("it reports a package with no handler, rather than passing over nothing", func(t *testing.T) {
		root := t.TempDir()
		guard.Write(t, root, "go.mod", "module example.com/fixture\n")
		guard.Write(t, root, "internal/cli/cli.go", "package cli\n")

		got := handlerBreaches(t, root)

		want := []string{"found no Run handler in internal/cli: the guard reads the wrong directory"}
		if !slices.Equal(got, want) {
			t.Errorf("handlerBreaches(empty) = %q, want %q", got, want)
		}
	})

	t.Run("it reports each handler that takes or returns anything else", func(t *testing.T) {
		root := t.TempDir()
		guard.Write(t, root, "go.mod", "module example.com/fixture\n")
		guard.Write(t, root, "internal/cli/input.go", `package cli

type Input struct{}

type ListInput struct {
	Input
	Ready bool
}

type Options struct{ Ready bool }
`)
		guard.Write(t, root, "internal/cli/handlers.go", `package cli

import "context"

func RunShow(ctx context.Context, in Input) error { return nil }

func RunList(ctx context.Context, in ListInput) error { return nil }

func RunStats(ctx context.Context, o Options) error { return nil }

func RunReady(ctx context.Context, in Input, ready bool) error { return nil }

func RunInit(ctx context.Context, in Input) (string, error) { return "", nil }

func RunRebuild(ctx context.Context, in *Input) error { return nil }

func RunUpdate(in Input) error { return nil }

func RunCreate(in Input, ctx context.Context) error { return nil }

func RunNote(ctx Context, in Input) error { return nil }

func Runner(n int) {}

func runDoctor(dir string) error { return nil }

type App struct{}

func (a *App) Run(ctx context.Context, args []string) int { return 0 }
`)
		guard.Write(t, root, "internal/cli/handlers_test.go", `package cli

func RunFake(n int) {}
`)

		got := handlerBreaches(t, root)

		want := []string{
			"internal/cli/handlers.go:9: RunStats breaks the handler signature: take a context.Context, then Input or a struct embedding it, and return error alone",
			"internal/cli/handlers.go:11: RunReady breaks the handler signature: take a context.Context, then Input or a struct embedding it, and return error alone",
			"internal/cli/handlers.go:13: RunInit breaks the handler signature: take a context.Context, then Input or a struct embedding it, and return error alone",
			"internal/cli/handlers.go:15: RunRebuild breaks the handler signature: take a context.Context, then Input or a struct embedding it, and return error alone",
			"internal/cli/handlers.go:17: RunUpdate breaks the handler signature: take a context.Context, then Input or a struct embedding it, and return error alone",
			"internal/cli/handlers.go:19: RunCreate breaks the handler signature: take a context.Context, then Input or a struct embedding it, and return error alone",
			"internal/cli/handlers.go:21: RunNote breaks the handler signature: take a context.Context, then Input or a struct embedding it, and return error alone",
		}
		if !slices.Equal(got, want) {
			t.Errorf("handlerBreaches(fixture) = %q, want %q", got, want)
		}
	})
}

// handlerName is a command's handler: Run, then the command.
var handlerName = regexp.MustCompile(`^Run[A-Z]`)

// handlerBreaches are the handlers of internal/cli under root, functions named
// Run<Command>, that take anything but a context.Context then one Input, or
// one struct embedding Input, or return anything but an error.
func handlerBreaches(t *testing.T, root string) []string {
	t.Helper()
	var files []guard.File
	for _, f := range guard.Files(t, root) {
		if path.Dir(f.Path) == "internal/cli" && !f.IsTest() {
			files = append(files, f)
		}
	}
	inputs := inputTypes(files)
	var problems []string
	handlers := 0
	for _, f := range files {
		for _, decl := range f.AST.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || !handlerName.MatchString(fn.Name.Name) {
				continue
			}
			handlers++
			if !takesInput(fn.Type.Params, f.ImportName("context"), inputs) || !isIdent(fn.Type.Results, "error") {
				problems = append(problems, f.At(fn.Pos())+": "+fn.Name.Name+" breaks the handler signature: take a context.Context, then Input or a struct embedding it, and return error alone")
			}
		}
	}
	if handlers == 0 {
		return []string{"found no Run handler in internal/cli: the guard reads the wrong directory"}
	}
	return problems
}

// inputTypes names Input and every struct type of files that embeds it.
func inputTypes(files []guard.File) []string {
	inputs := []string{"Input"}
	for _, f := range files {
		ast.Inspect(f.AST, func(n ast.Node) bool {
			spec, ok := n.(*ast.TypeSpec)
			if !ok {
				return true
			}
			if st, ok := spec.Type.(*ast.StructType); ok && slices.ContainsFunc(st.Fields.List, embedsInput) {
				inputs = append(inputs, spec.Name.Name)
			}
			return false
		})
	}
	return inputs
}

func embedsInput(field *ast.Field) bool {
	id, ok := field.Type.(*ast.Ident)
	return len(field.Names) == 0 && ok && id.Name == "Input"
}

// takesInput reports whether params is a context.Context, context being
// imported as contextPkg, then one parameter of one of the input types.
func takesInput(params *ast.FieldList, contextPkg string, inputs []string) bool {
	if params == nil || len(params.List) != 2 || len(params.List[0].Names) > 1 {
		return false
	}
	in := &ast.FieldList{List: params.List[1:]}
	return guard.IsSelector(params.List[0].Type, contextPkg, "Context") &&
		slices.ContainsFunc(inputs, func(input string) bool { return isIdent(in, input) })
}

// isIdent reports whether fields is one field, of at most one name, whose type
// is the identifier name.
func isIdent(fields *ast.FieldList, name string) bool {
	if fields == nil || len(fields.List) != 1 || len(fields.List[0].Names) > 1 {
		return false
	}
	id, ok := fields.List[0].Type.(*ast.Ident)
	return ok && id.Name == name
}

func TestNoErrorMessageCarriesItsFix(t *testing.T) {
	for _, problem := range fixesInMessages(t, testutil.FindRepoRoot(t)) {
		t.Error(problem)
	}
}

func TestTheFixGuardFindsWhatItGuardsAgainst(t *testing.T) {
	t.Run("it reports a module making no error, rather than passing over nothing", func(t *testing.T) {
		root := t.TempDir()
		guard.Write(t, root, "go.mod", "module example.com/fixture\n")
		guard.Write(t, root, "internal/cli/cli.go", "package cli\n")

		got := fixesInMessages(t, root)

		want := []string{"found no errors.New or fmt.Errorf: the guard reads the wrong directory"}
		if !slices.Equal(got, want) {
			t.Errorf("fixesInMessages(empty) = %q, want %q", got, want)
		}
	})

	t.Run("it reports each message written with a fix in it", func(t *testing.T) {
		root := t.TempDir()
		guard.Write(t, root, "go.mod", "module example.com/fixture\n")
		guard.Write(t, root, "internal/cli/dep.go", `package cli

import (
	"errors"
	"fmt"
)

var (
	errBroken  = errors.New("unknown sub-command\nadd or remove")
	errUsage   = errors.New("unknown sub-command. Usage: tick dep add <id> <id>")
	errHelp    = fmt.Errorf("unknown command %q. Run tick help for usage", "x")
	errSpaced  = errors.New(`+"`two\nlines`"+`)
	errPlain   = errors.New("unknown sub-command")
	errWrapped = fmt.Errorf("reading tasks: %w", errPlain)
	fix        = "Usage: tick dep add <id> <id>"
)
`)
		guard.Write(t, root, "internal/cli/dep_test.go", `package cli

import "errors"

var errFixture = errors.New("Usage: tick dep")
`)

		got := fixesInMessages(t, root)

		want := []string{
			"internal/cli/dep.go:9: an error's message carries a line break: give the fix through withFix, on a line of its own",
			"internal/cli/dep.go:10: an error's message carries \"Usage:\": give the fix through withFix, on a line of its own",
			"internal/cli/dep.go:11: an error's message carries \"tick help\": give the fix through withFix, on a line of its own",
			"internal/cli/dep.go:12: an error's message carries a line break: give the fix through withFix, on a line of its own",
		}
		if !slices.Equal(got, want) {
			t.Errorf("fixesInMessages(fixture) = %q, want %q", got, want)
		}
	})
}

// fixWords are words only a fix holds: a usage line, or a pointer to help.
var fixWords = []string{"Usage:", "tick help"}

// fixesInMessages are the error messages written in errors.New or fmt.Errorf
// in the non-test files under root that hold a fix: the renderer prints a fix
// on a line of its own, asked through Fix(), so a message holds none.
func fixesInMessages(t *testing.T, root string) []string {
	t.Helper()
	var problems []string
	messages := 0
	for _, f := range guard.Files(t, root) {
		if f.IsTest() {
			continue
		}
		errorsPkg, fmtPkg := f.ImportName("errors"), f.ImportName("fmt")
		ast.Inspect(f.AST, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) == 0 {
				return true
			}
			if !guard.IsSelector(call.Fun, errorsPkg, "New") && !guard.IsSelector(call.Fun, fmtPkg, "Errorf") {
				return true
			}
			messages++
			if fix := fixIn(call.Args[0]); fix != "" {
				problems = append(problems, f.At(call.Pos())+": an error's message carries "+fix+": give the fix through withFix, on a line of its own")
			}
			return true
		})
	}
	if messages == 0 {
		return []string{"found no errors.New or fmt.Errorf: the guard reads the wrong directory"}
	}
	return problems
}

// fixIn says what of a fix the message msg holds, if it is a string written in
// place, or is "" where it holds none.
func fixIn(msg ast.Expr) string {
	lit, ok := msg.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return ""
	}
	text, err := strconv.Unquote(lit.Value)
	if err != nil {
		return ""
	}
	if strings.Contains(text, "\n") {
		return "a line break"
	}
	for _, word := range fixWords {
		if strings.Contains(text, word) {
			return strconv.Quote(word)
		}
	}
	return ""
}
