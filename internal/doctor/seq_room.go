package doctor

import (
	"github.com/leeovery/tick/internal/task"
)

// SeqRoomCheck reports a store whose tasks without a sequence cannot all be
// numbered above the highest one carried without reaching the largest int.
// The store refuses to load such a file, so every command fails until the
// sequence is lowered. It is read-only and never modifies the file.
type SeqRoomCheck struct{}

// Run executes the sequence room check against the scan of tasks.jsonl,
// judging the tasks that load through the store's own rule. It returns one
// SeverityError result naming the task carrying the highest sequence, or a
// single passing result.
func (c *SeqRoomCheck) Run(_ string, scan Scan) []CheckResult {
	const checkName = "Sequence room"

	if scan.Err != nil {
		return unreadableTasksResult(checkName, scan.Err)
	}

	if err := scan.seqRoom(); err != nil {
		return []CheckResult{{
			Name:       checkName,
			Passed:     false,
			Severity:   SeverityError,
			Details:    err.Error(),
			Suggestion: "Lower that seq in tasks.jsonl, or give each task without one a seq of its own",
		}}
	}

	return []CheckResult{{
		Name:   checkName,
		Passed: true,
	}}
}

// seqRoom returns the store's refusal to number the loaded tasks without a
// sequence, or nil when it can.
func (s Scan) seqRoom() error {
	var tasks []task.Task
	for line := range s.loaded() {
		tasks = append(tasks, line.Task)
	}
	return task.ValidateSeqRoom(tasks)
}
