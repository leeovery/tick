package task_test

import (
	"go/ast"
	"go/types"
	"slices"
	"strings"
	"testing"

	"github.com/leeovery/tick/internal/guard"
	"github.com/leeovery/tick/internal/testutil"
)

// statusSetters are the functions that assign a task's Status, as
// "path:function": the state machine's one change, which ApplyUserTransition
// and ApplySystemTransition alone reach, and loading a task as stored, which
// changes nothing.
var statusSetters = []string{
	"internal/task/state_machine.go:changeStatus",
	"internal/task/task.go:Task.UnmarshalJSON",
}

func TestOnlyTheStateMachineChangesAStatus(t *testing.T) {
	for _, problem := range statusAssignments(t, testutil.FindRepoRoot(t)) {
		t.Error(problem)
	}
}

func TestTheStatusGuardFindsWhatItGuardsAgainst(t *testing.T) {
	root := t.TempDir()
	guard.Write(t, root, "go.mod", "module example.com/fixture\n")
	guard.Write(t, root, "internal/task/state_machine.go", `package task

type Task struct{ Status, Title string }

func changeStatus(t *Task, to string) { t.Status = to }
`)
	guard.Write(t, root, "internal/cli/close.go", `package cli

import "example.com/fixture/internal/task"

func Close(t *task.Task) {
	t.Status = "done"
}

func Create() task.Task {
	return task.Task{Status: "open"}
}

type filter struct{ Status string }

func Filter() filter {
	var f filter
	f.Status = "done"
	return f
}

type row struct{ task.Task }

func Reopen(r *row) {
	r.Status = "open"
}

func Rename(t *task.Task) { t.Title = "renamed" }
`)
	guard.Write(t, root, "internal/cli/close_test.go", `package cli

import "example.com/fixture/internal/task"

func fixture(t *task.Task) { t.Status = "done" }
`)

	got := statusAssignments(t, root)

	want := []string{
		"internal/cli/close.go:6: assigns a task's status: change it through task.ApplyUserTransition or task.ApplySystemTransition",
		"internal/cli/close.go:24: assigns a task's status: change it through task.ApplyUserTransition or task.ApplySystemTransition",
	}
	if !slices.Equal(got, want) {
		t.Errorf("statusAssignments(fixture) = %q, want %q", got, want)
	}
}

// statusAssignments are the assignments to a task's Status in the non-test
// files under root, but in statusSetters. A task is a Task of the module's
// internal/task, so another type's Status field, a filter's, is no breach.
func statusAssignments(t *testing.T, root string) []string {
	t.Helper()
	var problems []string
	for _, pkg := range guard.Packages(t, root) {
		for _, f := range pkg.Files {
			for _, decl := range f.AST.Decls {
				if !slices.Contains(statusSetters, f.Path+":"+guard.FuncName(decl)) {
					problems = append(problems, statusAssignmentsIn(f, decl, pkg.Info)...)
				}
			}
		}
	}
	return problems
}

func statusAssignmentsIn(f guard.File, decl ast.Decl, info *types.Info) []string {
	var problems []string
	ast.Inspect(decl, func(n ast.Node) bool {
		if assign, ok := n.(*ast.AssignStmt); ok {
			for _, lhs := range assign.Lhs {
				if isTaskStatus(info, lhs) {
					problems = append(problems, f.At(lhs.Pos())+": assigns a task's status: change it through task.ApplyUserTransition or task.ApplySystemTransition")
				}
			}
		}
		return true
	})
	return problems
}

// isTaskStatus reports whether expr selects the Status field of internal/task's
// Task, through a pointer or a struct embedding a Task too.
func isTaskStatus(info *types.Info, expr ast.Expr) bool {
	sel, ok := expr.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	s := info.Selections[sel]
	if s == nil || s.Kind() != types.FieldVal {
		return false
	}
	pkg := s.Obj().Pkg()
	if pkg == nil || !strings.HasSuffix(pkg.Path(), "/internal/task") {
		return false
	}
	task, ok := pkg.Scope().Lookup("Task").(*types.TypeName)
	if !ok {
		return false
	}
	status, _, _ := types.LookupFieldOrMethod(task.Type(), false, pkg, "Status")
	return status == s.Obj()
}
