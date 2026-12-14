package cli

import (
	"testing"
)

const wrongTypedTaskLine = `{"id":"tick-a1b2c3","title":"T","status":"open","priority":"high","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}`

func assertStoreReadError(t *testing.T, dir string, want string, args ...string) {
	t.Helper()
	stdout, stderr, code := runTick(t, dir, args...)
	if code != 1 {
		t.Fatalf("%v exit code = %d, want 1; stdout = %q", args, code, stdout)
	}
	if stderr != "Error: could not parse tasks.jsonl: "+want+"\n" {
		t.Errorf("%v stderr = %q, want %q", args, stderr, "Error: could not parse tasks.jsonl: "+want+"\n")
	}
}

func TestStoreReadErrors(t *testing.T) {
	wrongTyped := "line 2 (tick-a1b2c3): priority must be a whole number"

	t.Run("it names the line, task and reason of a wrong-typed field on list", func(t *testing.T) {
		dir, _ := setupRawProject(t, jsonlOf(plainTaskLine("tick-aaa111"), wrongTypedTaskLine))
		assertStoreReadError(t, dir, wrongTyped, "list")
	})

	t.Run("it names the same line, task and reason on create and rebuild", func(t *testing.T) {
		dir, _ := setupRawProject(t, jsonlOf(plainTaskLine("tick-aaa111"), wrongTypedTaskLine))
		assertStoreReadError(t, dir, wrongTyped, "create", "New task")
		assertStoreReadError(t, dir, wrongTyped, "rebuild")
	})

	t.Run("it names the line, task and timestamp reason of an unparseable created", func(t *testing.T) {
		dir, _ := setupRawProject(t, jsonlOf(plainTaskLine("tick-aaa111"),
			`{"id":"tick-a1b2c3","title":"T","status":"open","priority":2,"created":"yesterday","updated":"2026-01-19T10:00:00Z"}`))
		assertStoreReadError(t, dir,
			`line 2 (tick-a1b2c3): created "yesterday" must be a timestamp such as 2026-01-15T10:30:00Z`,
			"list")
	})

	t.Run("it names a malformed-JSON or whitespace-only line by number alone", func(t *testing.T) {
		for bad, reason := range map[string]string{
			`{"id":"tick-a1b2c3","title":`: "not valid JSON",
			"   ":                          "not valid JSON",
			"not valid json":               "not valid JSON",
		} {
			t.Run(bad, func(t *testing.T) {
				dir, _ := setupRawProject(t, jsonlOf(plainTaskLine("tick-aaa111"), bad))
				assertStoreReadError(t, dir, "line 2: "+reason, "list")
			})
		}
	})

	t.Run("it names a failing line with no string id by number alone", func(t *testing.T) {
		emptyCreated := "created must be a timestamp such as 2026-01-15T10:30:00Z"
		for bad, reason := range map[string]string{
			`{"title":"T"}`: emptyCreated,
			`{"id":42,"title":"T","status":"open","priority":2,"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}`: "id must be a string",
			`null`: "not a JSON object",
			`[]`:   "not a JSON object",
		} {
			t.Run(bad, func(t *testing.T) {
				dir, _ := setupRawProject(t, jsonlOf(plainTaskLine("tick-aaa111"), bad))
				assertStoreReadError(t, dir, "line 2: "+reason, "list")
			})
		}
	})

	t.Run("it counts a skipped empty line 2 when naming a wrong-typed task on line 3", func(t *testing.T) {
		dir, _ := setupRawProject(t, jsonlOf(plainTaskLine("tick-aaa111"), "", wrongTypedTaskLine))
		assertStoreReadError(t, dir,
			"line 3 (tick-a1b2c3): priority must be a whole number",
			"list")
	})
}
