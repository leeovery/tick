package cli

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/leeovery/tick/internal/doctor"
)

// RunDoctor executes the doctor diagnostic command, writing the report to
// stdout and returning the exit code the report maps to, or the error of a
// failed write. Doctor is read-only and never modifies data.
func RunDoctor(ctx context.Context, stdout io.Writer, tickDir string) (int, error) {
	runner := doctor.NewDiagnosticRunner()
	runner.Register(&doctor.CacheStalenessCheck{})
	runner.Register(&doctor.JsonlSyntaxCheck{})
	runner.Register(&doctor.IdFormatCheck{})
	runner.Register(&doctor.DuplicateIdCheck{})
	runner.Register(&doctor.OrphanedParentCheck{})
	runner.Register(&doctor.OrphanedDependencyCheck{})
	runner.Register(&doctor.SelfReferentialDepCheck{})
	runner.Register(&doctor.DependencyCycleCheck{})
	runner.Register(&doctor.ChildBlockedByParentCheck{})
	runner.Register(&doctor.ParentDoneWithOpenChildrenCheck{})
	runner.Register(&doctor.DuplicateSeqCheck{})
	runner.Register(&doctor.RepeatedListValueCheck{})
	runner.Register(&doctor.StatusValueCheck{})

	lines, err := doctor.ScanJSONLines(ctx, tickDir)
	ctx = doctor.WithScan(ctx, lines, err)

	report := runner.RunAll(ctx, tickDir)

	var b strings.Builder
	doctor.FormatReport(&b, report)
	if err := printText(stdout, b.String()); err != nil {
		return 0, err
	}

	return doctor.ExitCode(report), nil
}

// handleDoctor implements the doctor subcommand. It discovers the .tick directory, naming
// it through logger, and delegates to RunDoctor. Unlike other commands, doctor bypasses
// the format/formatter machinery and always outputs human-readable text.
func (a *App) handleDoctor(logger *VerboseLogger) int {
	dir, err := a.Getwd()
	if err != nil {
		fmt.Fprintf(a.Stderr, "Error: could not determine working directory: %s\n", err)
		return 1
	}

	tickDir, err := locateTickDir(dir, logger)
	if err != nil {
		fmt.Fprintf(a.Stderr, "Error: Not a tick project (no .tick directory found)\n")
		return 1
	}

	code, err := RunDoctor(context.Background(), a.Stdout, tickDir)
	if err != nil {
		return a.exitCode(err)
	}
	return code
}
