package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/leeovery/tick/internal/doctor"
)

// newDoctorRunner returns a runner holding every diagnostic check, in the
// order doctor reports them.
func newDoctorRunner() *doctor.DiagnosticRunner {
	runner := doctor.NewDiagnosticRunner()
	runner.Register(&doctor.CacheStalenessCheck{})
	runner.Register(&doctor.JsonlSyntaxCheck{})
	runner.Register(&doctor.IDFormatCheck{})
	runner.Register(&doctor.DuplicateIDCheck{})
	runner.Register(&doctor.OrphanedParentCheck{})
	runner.Register(&doctor.OrphanedDependencyCheck{})
	runner.Register(&doctor.SelfReferentialDepCheck{})
	runner.Register(&doctor.DependencyCycleCheck{})
	runner.Register(&doctor.ChildBlockedByParentCheck{})
	runner.Register(&doctor.ParentDoneWithOpenChildrenCheck{})
	runner.Register(&doctor.DuplicateSeqCheck{})
	runner.Register(&doctor.SeqRoomCheck{})
	runner.Register(&doctor.RepeatedListValueCheck{})
	runner.Register(&doctor.StatusValueCheck{})
	return runner
}

// errDoctorFoundErrors is returned when doctor's report, already written,
// found an error-severity problem.
var errDoctorFoundErrors = fmt.Errorf("doctor found errors: %w", errReported)

// RunDoctor runs runner's checks against tickDir and writes the report to
// stdout. It returns errDoctorFoundErrors when the report holds an error,
// warnings alone passing, or the error of a failed write. Doctor is read-only
// and never modifies data.
func RunDoctor(stdout io.Writer, runner *doctor.DiagnosticRunner, tickDir string) error {
	report := runner.RunAll(tickDir)

	var b strings.Builder
	doctor.FormatReport(&b, report)
	if err := printText(stdout, b.String()); err != nil {
		return err
	}

	if report.HasErrors() {
		return errDoctorFoundErrors
	}
	return nil
}

// handleDoctor implements the doctor subcommand. It discovers the .tick directory, naming
// it through logger, and delegates to RunDoctor. Unlike other commands, doctor bypasses
// the format/formatter machinery and always outputs human-readable text.
func (a *App) handleDoctor(logger *VerboseLogger) error {
	dir, err := a.Getwd()
	if err != nil {
		return fmt.Errorf("could not determine working directory: %w", err)
	}

	tickDir, err := locateTickDir(dir, logger)
	if err != nil {
		return err
	}

	return RunDoctor(a.Stdout, newDoctorRunner(), tickDir)
}
