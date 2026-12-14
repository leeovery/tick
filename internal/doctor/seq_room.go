package doctor

import (
	"context"

	"github.com/leeovery/tick/internal/task"
)

// SeqRoomCheck reports a store whose sequences leave no room: the tasks without
// a sequence cannot all be numbered above the highest one carried without
// reaching the largest int, so the store refuses to load it and every command
// fails; or, once they are numbered, a new task's sequence would reach it, so
// the store loads but every create fails. It is read-only and never modifies
// the file.
type SeqRoomCheck struct{}

// Run executes the sequence room check against the scan of tasks.jsonl,
// judging the tasks that load through the store's own rules. It returns one
// SeverityError result naming the task carrying the highest sequence, or a
// single passing result.
func (c *SeqRoomCheck) Run(_ context.Context, _ string, scan Scan) []CheckResult {
	const checkName = "Sequence room"

	if scan.Err != nil {
		return unreadableTasksResult(checkName, scan.Err)
	}

	if err := scan.seqRoom(); err != nil {
		return seqRoomFailure(checkName, err, "Lower that seq in tasks.jsonl, or give each task without one a seq of its own")
	}
	if err := task.ValidateNewSeqRoom(scan.loadedTasks()); err != nil {
		return seqRoomFailure(checkName, err, "Lower that seq in tasks.jsonl")
	}

	return []CheckResult{{
		Name:   checkName,
		Passed: true,
	}}
}

func seqRoomFailure(checkName string, err error, suggestion string) []CheckResult {
	return []CheckResult{{
		Name:       checkName,
		Passed:     false,
		Severity:   SeverityError,
		Details:    err.Error(),
		Suggestion: suggestion,
	}}
}

// seqRoom returns the store's refusal to number the loaded tasks without a
// sequence, or nil when it can.
func (s Scan) seqRoom() error {
	return task.ValidateSeqRoom(s.loadedTasks())
}

// loadedTasks returns the tasks scan loads, in line order.
func (s Scan) loadedTasks() []task.Task {
	var tasks []task.Task
	for line := range s.loaded() {
		tasks = append(tasks, line.Task)
	}
	return tasks
}
