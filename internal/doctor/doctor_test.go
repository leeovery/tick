package doctor

import (
	"context"
	"testing"
)

// stubCheck is a test double that returns preconfigured results.
type stubCheck struct {
	results []CheckResult
	called  bool
}

func (s *stubCheck) Run(_ context.Context, _ string, _ Scan) []CheckResult {
	s.called = true
	return s.results
}

func newPassingCheck(name string) *stubCheck {
	return &stubCheck{
		results: []CheckResult{
			{Name: name, Passed: true, Severity: SeverityError},
		},
	}
}

func newFailingCheck(name string, severity Severity) *stubCheck {
	return &stubCheck{
		results: []CheckResult{
			{Name: name, Passed: false, Severity: severity, Details: name + " failed", Suggestion: "Fix " + name},
		},
	}
}

func newMultiResultCheck(name string, count int) *stubCheck {
	results := make([]CheckResult, count)
	for i := range count {
		results[i] = CheckResult{
			Name:       name,
			Passed:     false,
			Severity:   SeverityError,
			Details:    name + " issue",
			Suggestion: "Fix it",
		}
	}
	return &stubCheck{results: results}
}

func TestDiagnosticRunner(t *testing.T) {
	t.Run("it returns empty report when zero checks are registered", func(t *testing.T) {
		runner := NewDiagnosticRunner()
		report := runner.RunAll(t.Context(), "")

		if len(report.Results) != 0 {
			t.Errorf("len(report.Results) = %d, want 0 results", len(report.Results))
		}
		if report.HasErrors() {
			t.Error("report.HasErrors() = true, want false for empty report")
		}
		if report.ErrorCount() != 0 {
			t.Errorf("report.ErrorCount() = %d, want 0", report.ErrorCount())
		}
		if report.WarningCount() != 0 {
			t.Errorf("report.WarningCount() = %d, want 0", report.WarningCount())
		}
	})

	t.Run("it runs a single passing check and returns one result with Passed true", func(t *testing.T) {
		runner := NewDiagnosticRunner()
		runner.Register(newPassingCheck("Cache"))
		report := runner.RunAll(t.Context(), "")

		if len(report.Results) != 1 {
			t.Fatalf("len(report.Results) = %d, want 1 result", len(report.Results))
		}
		if !report.Results[0].Passed {
			t.Errorf("report.Results[0].Passed = false with details %q, want true", report.Results[0].Details)
		}
		if report.Results[0].Name != "Cache" {
			t.Errorf("name = %q, want %q", report.Results[0].Name, "Cache")
		}
	})

	t.Run("it runs a single failing check and returns one result with Passed false", func(t *testing.T) {
		runner := NewDiagnosticRunner()
		runner.Register(newFailingCheck("JSONL syntax", SeverityError))
		report := runner.RunAll(t.Context(), "")

		if len(report.Results) != 1 {
			t.Fatalf("len(report.Results) = %d, want 1 result", len(report.Results))
		}
		if report.Results[0].Passed {
			t.Errorf("report.Results[0].Passed = true with details %q, want false", report.Results[0].Details)
		}
		if report.Results[0].Details == "" {
			t.Error(`report.Results[0].Details = "", want the failure described`)
		}
		if report.Results[0].Suggestion == "" {
			t.Error(`report.Results[0].Suggestion = "", want a fix`)
		}
	})

	t.Run("it runs all checks when all pass — report has no errors", func(t *testing.T) {
		runner := NewDiagnosticRunner()
		runner.Register(newPassingCheck("Cache"))
		runner.Register(newPassingCheck("JSONL syntax"))
		runner.Register(newPassingCheck("ID uniqueness"))
		report := runner.RunAll(t.Context(), "")

		if len(report.Results) != 3 {
			t.Fatalf("len(report.Results) = %d, want 3 results", len(report.Results))
		}
		if report.HasErrors() {
			t.Error("report.HasErrors() = true, want false when all pass")
		}
	})

	t.Run("it runs all checks when all fail — report collects all failures", func(t *testing.T) {
		runner := NewDiagnosticRunner()
		runner.Register(newFailingCheck("Cache", SeverityError))
		runner.Register(newFailingCheck("JSONL syntax", SeverityError))
		runner.Register(newFailingCheck("ID uniqueness", SeverityError))
		report := runner.RunAll(t.Context(), "")

		if len(report.Results) != 3 {
			t.Fatalf("len(report.Results) = %d, want 3 results", len(report.Results))
		}
		if !report.HasErrors() {
			t.Error("report.HasErrors() = false, want true when all fail")
		}
		if report.ErrorCount() != 3 {
			t.Errorf("report.ErrorCount() = %d, want 3", report.ErrorCount())
		}
	})

	t.Run("it runs all checks with mixed pass/fail — report contains both", func(t *testing.T) {
		runner := NewDiagnosticRunner()
		runner.Register(newPassingCheck("Cache"))
		runner.Register(newFailingCheck("JSONL syntax", SeverityError))
		runner.Register(newPassingCheck("ID uniqueness"))
		report := runner.RunAll(t.Context(), "")

		if len(report.Results) != 3 {
			t.Fatalf("len(report.Results) = %d, want 3 results", len(report.Results))
		}

		passCount := 0
		failCount := 0
		for _, r := range report.Results {
			if r.Passed {
				passCount++
			} else {
				failCount++
			}
		}
		if passCount != 2 {
			t.Errorf("passCount = %d, want 2 passing results", passCount)
		}
		if failCount != 1 {
			t.Errorf("failCount = %d, want 1 failing result", failCount)
		}
	})

	t.Run("it does not short-circuit — failing check does not prevent subsequent checks from running", func(t *testing.T) {
		first := newFailingCheck("Cache", SeverityError)
		second := newPassingCheck("JSONL syntax")
		third := newPassingCheck("ID uniqueness")

		runner := NewDiagnosticRunner()
		runner.Register(first)
		runner.Register(second)
		runner.Register(third)
		runner.RunAll(t.Context(), "")

		if !first.called {
			t.Error("RunAll ran no first check, want every check run")
		}
		if !second.called {
			t.Error("RunAll skipped the second check after the first failed, want every check run")
		}
		if !third.called {
			t.Error("RunAll skipped the third check after the first failed, want every check run")
		}
	})

	t.Run("it preserves registration order in results", func(t *testing.T) {
		runner := NewDiagnosticRunner()
		runner.Register(newPassingCheck("Alpha"))
		runner.Register(newPassingCheck("Beta"))
		runner.Register(newPassingCheck("Gamma"))
		report := runner.RunAll(t.Context(), "")

		expected := []string{"Alpha", "Beta", "Gamma"}
		if len(report.Results) != len(expected) {
			t.Fatalf("len(report.Results) = %d, want %d results", len(report.Results), len(expected))
		}
		for i, name := range expected {
			if report.Results[i].Name != name {
				t.Errorf("result[%d].Name = %q, want %q", i, report.Results[i].Name, name)
			}
		}
	})

	t.Run("it collects multiple results from a single check", func(t *testing.T) {
		runner := NewDiagnosticRunner()
		runner.Register(newMultiResultCheck("Orphaned references", 3))
		report := runner.RunAll(t.Context(), "")

		if len(report.Results) != 3 {
			t.Fatalf("len(report.Results) = %d, want 3 results from single check", len(report.Results))
		}
		for i, r := range report.Results {
			if r.Name != "Orphaned references" {
				t.Errorf("result[%d].Name = %q, want %q", i, r.Name, "Orphaned references")
			}
		}
	})
}

func TestDiagnosticReport(t *testing.T) {
	t.Run("HasErrors returns true when any error-severity result has Passed false", func(t *testing.T) {
		report := DiagnosticReport{
			Results: []CheckResult{
				{Name: "Cache", Passed: true, Severity: SeverityError},
				{Name: "JSONL", Passed: false, Severity: SeverityError, Details: "bad"},
			},
		}
		if !report.HasErrors() {
			t.Error("report.HasErrors() = false, want true when error-severity result has Passed false")
		}
	})

	t.Run("HasErrors returns false when only warnings exist", func(t *testing.T) {
		report := DiagnosticReport{
			Results: []CheckResult{
				{Name: "Cache", Passed: true, Severity: SeverityError},
				{Name: "Parent done", Passed: false, Severity: SeverityWarning, Details: "suspicious"},
			},
		}
		if report.HasErrors() {
			t.Error("report.HasErrors() = true, want false when only warning-severity failures exist")
		}
	})

	t.Run("ErrorCount counts only error-severity failures", func(t *testing.T) {
		report := DiagnosticReport{
			Results: []CheckResult{
				{Name: "Cache", Passed: false, Severity: SeverityError, Details: "stale"},
				{Name: "Parent done", Passed: false, Severity: SeverityWarning, Details: "suspicious"},
				{Name: "JSONL", Passed: false, Severity: SeverityError, Details: "bad"},
				{Name: "IDs", Passed: true, Severity: SeverityError},
			},
		}
		if report.ErrorCount() != 2 {
			t.Errorf("report.ErrorCount() = %d, want 2", report.ErrorCount())
		}
	})

	t.Run("WarningCount counts only warning-severity failures", func(t *testing.T) {
		report := DiagnosticReport{
			Results: []CheckResult{
				{Name: "Cache", Passed: false, Severity: SeverityError, Details: "stale"},
				{Name: "Parent done", Passed: false, Severity: SeverityWarning, Details: "suspicious"},
				{Name: "IDs", Passed: true, Severity: SeverityWarning},
			},
		}
		if report.WarningCount() != 1 {
			t.Errorf("report.WarningCount() = %d, want 1", report.WarningCount())
		}
	})

	t.Run("HasErrors returns false for empty report", func(t *testing.T) {
		report := DiagnosticReport{}
		if report.HasErrors() {
			t.Error("report.HasErrors() = true, want false for empty report")
		}
		if report.ErrorCount() != 0 {
			t.Errorf("report.ErrorCount() = %d, want 0", report.ErrorCount())
		}
		if report.WarningCount() != 0 {
			t.Errorf("report.WarningCount() = %d, want 0", report.WarningCount())
		}
	})
}
