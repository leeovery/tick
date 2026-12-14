package cli

import (
	"context"
	"fmt"

	"github.com/leeovery/tick/internal/doctor"
	"github.com/leeovery/tick/internal/storage"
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
	runner.Register(&doctor.ParentCycleCheck{})
	runner.Register(&doctor.OrphanedDependencyCheck{})
	runner.Register(&doctor.SelfReferentialDepCheck{})
	runner.Register(&doctor.DependencyCycleCheck{})
	runner.Register(&doctor.ChildBlockedByParentCheck{})
	runner.Register(&doctor.ParentDoneWithOpenChildrenCheck{})
	runner.Register(&doctor.CancelledAncestorCheck{})
	runner.Register(&doctor.DuplicateSeqCheck{})
	runner.Register(&doctor.SeqRoomCheck{})
	runner.Register(&doctor.RepeatedListValueCheck{})
	runner.Register(&doctor.StatusValueCheck{})
	runner.Register(&doctor.PriorityValueCheck{})
	runner.Register(&doctor.TypeValueCheck{})
	return runner
}

// errDoctorFoundErrors is returned when doctor's report, already written,
// found an error-severity problem.
var errDoctorFoundErrors = fmt.Errorf("doctor found errors: %w", errReported)

// RunDoctor runs the input's checks against its tick directory and writes the
// report to the input's stdout. It returns errDoctorFoundErrors when the report holds an error,
// warnings alone passing, or the error of a failed write. A report ctx ended
// during is not written, as its checks may have been cut short: ctx's error is
// returned instead. Doctor is read-only and never modifies data. The checks run
// under the shared lock, as a read does, so no write lands between their
// reads of tasks.jsonl and cache.db; a lock it cannot take fails it as it
// fails a read.
func RunDoctor(ctx context.Context, in DoctorInput) error {
	var report doctor.DiagnosticReport
	if err := storage.WithSharedLock(ctx, in.TickDir, func() { report = in.Runner.RunAll(ctx, in.TickDir) }); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	if err := printText(in.Stdout, doctor.FormatReport(report)); err != nil {
		return err
	}

	if report.HasErrors() {
		return errDoctorFoundErrors
	}
	return nil
}

// runDoctorCommand implements the doctor subcommand. It discovers the .tick directory,
// naming it through the input's logger, and delegates to RunDoctor. Unlike other commands,
// doctor bypasses the format/formatter machinery and always outputs human-readable text.
func runDoctorCommand(ctx context.Context, in Input) error {
	tickDir, err := locateTickDir(in.Dir, in.Format.Logger)
	if err != nil {
		return err
	}

	return RunDoctor(ctx, DoctorInput{Input: in, Runner: newDoctorRunner(), TickDir: tickDir})
}
