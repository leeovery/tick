package task_test

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"
	"testing"

	"github.com/leeovery/tick/internal/guard"
	"github.com/leeovery/tick/internal/testutil"
)

// statusSetters are the functions that set a task's Status, as
// "path:function": the state machine's one change, which ApplyUserTransition
// and ApplySystemTransition alone reach; a new task's status; loading a task
// as stored, from tasks.jsonl or a cache row, which changes nothing; and
// tasktest's builder, which only tests import.
var statusSetters = []string{
	"internal/storage/detail.go:queryTaskRow",
	"internal/task/create.go:CreateInput.task",
	"internal/task/state_machine.go:changeStatus",
	"internal/task/task.go:Task.UnmarshalJSON",
	"internal/task/tasktest/tasktest.go:New",
	"internal/task/tasktest/tasktest.go:withStatus",
}

func TestOnlyTheStateMachineChangesAStatus(t *testing.T) {
	for _, problem := range statusSettings(t, testutil.FindRepoRoot(t), statusSetters) {
		t.Error(problem)
	}
}

func TestTheStatusGuardFindsWhatItGuardsAgainst(t *testing.T) {
	t.Run("it reports each way of setting a task's status outside the setters, and each setter with nothing left to allow", func(t *testing.T) {
		root := t.TempDir()
		guard.Write(t, root, "go.mod", "module example.com/fixture\n")
		guard.Write(t, root, "internal/task/task.go", `package task

type Task struct{ Status, Title string }

func changeStatus(t *Task, to string) { t.Status = to }
`)
		guard.Write(t, root, "internal/cli/close.go", `package cli

import (
	"encoding/json"

	"example.com/fixture/internal/task"
)

func Close(t *task.Task) {
	t.Status = "done"
}

func Create() task.Task {
	return task.Task{Status: "open"}
}

func Load(data []byte, t *task.Task) error {
	return json.Unmarshal(data, &t.Status)
}

func Point(t *task.Task) {
	p := &(t.Status)
	*p = "done"
}

type row struct{ task.Task }

func Reopen(r *row) {
	r.Status = "open"
}

type filter struct{ Status string }

func Filter() filter {
	f := filter{Status: "open"}
	f.Status = "done"
	_ = &f.Status
	return f
}

func Rename(t *task.Task) { t.Title = "renamed" }

func Read(t task.Task) string { return t.Status }
`)
		guard.Write(t, root, "internal/cli/close_test.go", `package cli

import "example.com/fixture/internal/task"

func fixture(t *task.Task) { t.Status = "done" }
`)

		got := statusSettings(t, root, []string{"internal/task/task.go:changeStatus", "internal/task/task.go:gone"})

		const fix = ": change it through task.ApplyUserTransition or task.ApplySystemTransition"
		want := []string{
			"internal/cli/close.go:10: assigns a task's status" + fix,
			"internal/cli/close.go:14: sets a task's status in a literal" + fix,
			"internal/cli/close.go:18: takes the address of a task's status" + fix,
			"internal/cli/close.go:22: takes the address of a task's status" + fix,
			"internal/cli/close.go:29: assigns a task's status" + fix,
			"internal/task/task.go:gone: breaks the rule no more; delete it from the allowance",
		}
		if !slices.Equal(got, want) {
			t.Errorf("statusSettings(fixture) = %q, want %q", got, want)
		}
	})

	t.Run("it reports a module with no task type, rather than passing over nothing", func(t *testing.T) {
		root := t.TempDir()
		guard.Write(t, root, "go.mod", "module example.com/fixture\n")
		guard.Write(t, root, "internal/cli/cli.go", "package cli\n")

		got := statusSettings(t, root, nil)

		want := []string{"found no Task in internal/task: the guard reads the wrong module"}
		if !slices.Equal(got, want) {
			t.Errorf("statusSettings(no task) = %q, want %q", got, want)
		}
	})
}

// statusSettings are the places the non-test files under root set a task's
// Status, but in the functions allowed, then the allowed entries no longer
// needed. Setting it is assigning it, taking its address, which a Scan or an
// Unmarshal writes through, or keying it in a Task literal. A task is a Task
// of the module's internal/task, so another type's Status field, a filter's,
// is no breach. Replacing a whole task from another Task value (*t = other)
// sets its status too, and syntax can't judge where that value came from:
// review holds that.
func statusSettings(t *testing.T, root string, allowed []string) []string {
	t.Helper()
	pkgs := guard.Packages(t, root)
	if !slices.ContainsFunc(pkgs, definesTask) {
		return []string{"found no Task in internal/task: the guard reads the wrong module"}
	}
	allow := guard.Allow(allowed...)
	var problems []string
	for _, pkg := range pkgs {
		for _, f := range pkg.Files {
			for _, decl := range f.AST.Decls {
				for _, s := range statusSettingsIn(f, decl, pkg.Info) {
					if !allow.Covers(f.Path, guard.FuncName(decl)) {
						problems = append(problems, s+": change it through task.ApplyUserTransition or task.ApplySystemTransition")
					}
				}
			}
		}
	}
	return append(problems, allow.Stale()...)
}

// definesTask reports whether pkg is internal/task, holding a Task with a
// Status field.
func definesTask(pkg guard.Package) bool {
	if !strings.HasSuffix(pkg.Path, "/internal/task") {
		return false
	}
	task, ok := pkg.Types.Scope().Lookup("Task").(*types.TypeName)
	if !ok {
		return false
	}
	status, _, _ := types.LookupFieldOrMethod(task.Type(), false, pkg.Types, "Status")
	return status != nil
}

// statusSettingsIn are where decl sets a task's Status, each saying how.
func statusSettingsIn(f guard.File, decl ast.Decl, info *types.Info) []string {
	var found []string
	ast.Inspect(decl, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			for _, lhs := range n.Lhs {
				if isTaskStatus(info, lhs) {
					found = append(found, f.At(lhs.Pos())+": assigns a task's status")
				}
			}
		case *ast.UnaryExpr:
			if n.Op == token.AND && isTaskStatus(info, n.X) {
				found = append(found, f.At(n.Pos())+": takes the address of a task's status")
			}
		case *ast.KeyValueExpr:
			if key, ok := n.Key.(*ast.Ident); ok && isStatusField(info.Uses[key]) {
				found = append(found, f.At(n.Pos())+": sets a task's status in a literal")
			}
		}
		return true
	})
	return found
}

// isTaskStatus reports whether expr, parenthesised or not, selects the Status
// field of internal/task's Task, through a pointer or a struct embedding a
// Task too.
func isTaskStatus(info *types.Info, expr ast.Expr) bool {
	sel, ok := ast.Unparen(expr).(*ast.SelectorExpr)
	if !ok {
		return false
	}
	s := info.Selections[sel]
	return s != nil && s.Kind() == types.FieldVal && isStatusField(s.Obj())
}

// isStatusField reports whether obj is internal/task's Task.Status.
func isStatusField(obj types.Object) bool {
	if obj == nil || obj.Pkg() == nil || !strings.HasSuffix(obj.Pkg().Path(), "/internal/task") {
		return false
	}
	task, ok := obj.Pkg().Scope().Lookup("Task").(*types.TypeName)
	if !ok {
		return false
	}
	status, _, _ := types.LookupFieldOrMethod(task.Type(), false, obj.Pkg(), "Status")
	return status == obj
}
