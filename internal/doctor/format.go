package doctor

import (
	"strconv"
	"strings"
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

	switch issueCount := report.ErrorCount() + report.WarningCount(); issueCount {
	case 0:
		b.WriteString("No issues found.\n")
	case 1:
		b.WriteString("1 issue found.\n")
	default:
		b.WriteString(strconv.Itoa(issueCount) + " issues found.\n")
	}
	return b.String()
}
