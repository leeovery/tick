package doctor

import (
	"strings"

	"github.com/leeovery/tick/internal/task"
)

// FormatReport is the human-readable text of the DiagnosticReport. Each result
// is a pass (✓) or fail (✗) line, followed by a summary count of issues.
func FormatReport(report DiagnosticReport) string {
	var b strings.Builder
	for _, r := range report.Results {
		if r.Passed {
			b.WriteString("✓ " + r.Name + ": OK\n")
			continue
		}
		b.WriteString("✗ " + r.Name + ": " + r.Details + "\n")
		if r.Suggestion != "" {
			b.WriteString("  → " + r.Suggestion + "\n")
		}
	}

	if len(report.Results) > 0 {
		b.WriteString("\n")
	}

	if issueCount := report.ErrorCount() + report.WarningCount(); issueCount == 0 {
		b.WriteString("No issues found.\n")
	} else {
		b.WriteString(task.CountOf(issueCount, "issue", "issues") + " found.\n")
	}
	return b.String()
}
