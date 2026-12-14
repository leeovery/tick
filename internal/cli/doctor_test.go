package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/gofrs/flock"
	"github.com/leeovery/tick/internal/storage"
	"github.com/leeovery/tick/internal/storage/storagetest"
)

// setupDoctorProjectCached creates a .tick/ directory holding content as
// tasks.jsonl, and a cache.db recording hash, built for the current schema.
func setupDoctorProjectCached(t *testing.T, content, hash string) (string, string) {
	t.Helper()
	dir := t.TempDir()
	tickDir := filepath.Join(dir, ".tick")
	if err := os.Mkdir(tickDir, 0755); err != nil {
		t.Fatalf("failed to create .tick/: %v", err)
	}
	if err := os.WriteFile(filepath.Join(tickDir, "tasks.jsonl"), []byte(content), 0644); err != nil {
		t.Fatalf("failed to create tasks.jsonl: %v", err)
	}
	storagetest.WriteStampedEmptyCache(t, filepath.Join(tickDir, "cache.db"), storage.CacheStamp{
		Hash:          hash,
		SchemaVersion: storage.CurrentSchemaVersion(),
	})
	return dir, tickDir
}

// setupDoctorProjectWithContent creates a .tick/ directory with the given
// tasks.jsonl content and a cache.db whose hash matches it (a fresh cache).
func setupDoctorProjectWithContent(t *testing.T, content string) (string, string) {
	t.Helper()
	h := sha256.Sum256([]byte(content))
	return setupDoctorProjectCached(t, content, hex.EncodeToString(h[:]))
}

// setupDoctorProjectWithContentStale creates a .tick/ directory with the given
// tasks.jsonl content and a cache.db whose hash does not match it (a stale
// cache).
func setupDoctorProjectWithContentStale(t *testing.T, content string) (string, string) {
	t.Helper()
	return setupDoctorProjectCached(t, content, "stale-hash-value")
}

// setupDoctorProject creates a .tick/ directory with an empty tasks.jsonl and
// a fresh cache.db.
func setupDoctorProject(t *testing.T) (string, string) {
	t.Helper()
	return setupDoctorProjectWithContent(t, "")
}

// setupDoctorProjectStale creates a .tick/ directory with one task in
// tasks.jsonl and a stale cache.db.
func setupDoctorProjectStale(t *testing.T) (string, string) {
	t.Helper()
	return setupDoctorProjectWithContentStale(t, `{"id":"tick-aaa111","title":"Test","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","status":"open"}`)
}

// doctorCheckNames names every check doctor runs, in the order it reports
// them.
var doctorCheckNames = []string{
	"Cache", "JSONL syntax", "ID format", "ID uniqueness",
	"Orphaned parents", "Parent cycles", "Orphaned dependencies",
	"Self-referential dependencies", "Dependency cycles",
	"Child blocked by parent", "Parent done with open children",
	"Open under cancelled ancestor", "Sequence uniqueness", "Sequence room",
	"Repeated list values", "Status values", "Priority values", "Type values",
}

// doctorReport is doctor's whole report: each check's passing line, but for
// the checks failed holds the lines of, then a blank line and summary.
func doctorReport(summary string, failed map[string]string) string {
	var b strings.Builder
	for _, name := range doctorCheckNames {
		if lines, ok := failed[name]; ok {
			b.WriteString(lines)
			continue
		}
		b.WriteString("✓ " + name + ": OK\n")
	}
	return b.String() + "\n" + summary + "\n"
}

// The failing lines of the checks the doctor tests trip.
const (
	staleCacheLines = "✗ Cache: cache.db is stale: its hash doesn't match tasks.jsonl\n" +
		"  → Run tick rebuild to refresh cache\n"
	badIDLines = "✗ ID format: line 1: ID \"bad-id\" is not tick- and 6 hex characters\n" +
		"  → Manual fix required\n"
	orphanLines = "✗ Orphaned parents: tick-ccc333 references non-existent parent tick-ffffff\n" +
		"  → Manual fix required\n"
	doneParentLines = "✗ Parent done with open children: tick-aaa111 is done but has open child tick-bbb222\n" +
		"  → Review whether parent was completed prematurely\n"
)

// healthyReport is doctor's report on a store with nothing wrong.
var healthyReport = doctorReport("No issues found.", nil)

// tickDirFiles reads every file in tickDir, by name.
func tickDirFiles(t *testing.T, tickDir string) map[string]string {
	t.Helper()
	entries, err := os.ReadDir(tickDir)
	if err != nil {
		t.Fatalf("failed to read %s: %v", tickDir, err)
	}
	files := map[string]string{}
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(tickDir, e.Name()))
		if err != nil {
			t.Fatalf("failed to read %s: %v", e.Name(), err)
		}
		files[e.Name()] = string(data)
	}
	return files
}

// changedFiles names the files added, removed or rewritten between before and
// after, sorted.
func changedFiles(before, after map[string]string) []string {
	var changed []string
	for name := range maps.Keys(before) {
		if data, ok := after[name]; !ok || data != before[name] {
			changed = append(changed, name)
		}
	}
	for name := range maps.Keys(after) {
		if _, ok := before[name]; !ok {
			changed = append(changed, name)
		}
	}
	slices.Sort(changed)
	return changed
}

func TestDoctor(t *testing.T) {
	t.Run("it reports every check passing and exits 0 on a healthy store", func(t *testing.T) {
		dir, _ := setupDoctorProject(t)

		stdout, stderr, exitCode := runTick(t, dir, "doctor")

		if exitCode != 0 {
			t.Errorf("doctor exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}
		if stdout != healthyReport {
			t.Errorf("doctor stdout = %q, want %q", stdout, healthyReport)
		}
		if stderr != "" {
			t.Errorf("doctor stderr = %q, want none", stderr)
		}
	})

	t.Run("it reports a stale cache as its one issue and exits 1", func(t *testing.T) {
		dir, _ := setupDoctorProjectStale(t)

		stdout, stderr, exitCode := runTick(t, dir, "doctor")

		if exitCode != 1 {
			t.Errorf("doctor exit code = %d, want 1; stderr = %q", exitCode, stderr)
		}
		if want := doctorReport("1 issue found.", map[string]string{"Cache": staleCacheLines}); stdout != want {
			t.Errorf("doctor stdout = %q, want %q", stdout, want)
		}
	})

	t.Run("it reports a missing .tick directory through the one error renderer", func(t *testing.T) {
		dir := t.TempDir() // No .tick directory

		stdout, stderr, code := runTick(t, dir, "doctor")

		if want := "Error: not a tick project (no .tick directory found)\nRun tick init to make one.\n"; stderr != want {
			t.Errorf("doctor stderr = %q, want %q", stderr, want)
		}
		if code != 1 {
			t.Errorf("doctor exit code = %d, want 1", code)
		}
		if stdout != "" {
			t.Errorf("doctor stdout = %q, want none", stdout)
		}
	})
}

func TestDoctorChangesNothingInTheTickDirectory(t *testing.T) {
	tests := []struct {
		name string
		seed func(t *testing.T) (string, string)
	}{
		{name: "an empty store with a fresh cache", seed: setupDoctorProject},
		{name: "a stale cache, which doctor does not rebuild", seed: setupDoctorProjectStale},
		{name: "two tasks with a fresh cache", seed: func(t *testing.T) (string, string) {
			return setupDoctorProjectWithContent(t, `{"id":"tick-aaa111","title":"Test1","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}
{"id":"tick-bbb222","title":"Test2","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}`)
		}},
		{name: "a store every check passes", seed: func(t *testing.T) (string, string) {
			return setupDoctorProjectWithContent(t, healthyAllChecksContent())
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir, tickDir := tt.seed(t)
			before := tickDirFiles(t, tickDir)

			runTick(t, dir, "doctor")

			if changed := changedFiles(before, tickDirFiles(t, tickDir)); len(changed) > 0 {
				t.Errorf("doctor changed %v in .tick/, want nothing changed", changed)
			}
		})
	}
}

func TestDoctorReportsEachCheckAndExits(t *testing.T) {
	const (
		task1      = `{"id":"tick-aaa111","title":"Test","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","status":"open"}`
		badID      = `{"id":"bad-id","title":"Test","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","status":"open"}`
		duplicates = `{"id":"tick-bbb222","title":"Dup1","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","status":"open"}
{"id":"tick-bbb222","title":"Dup2","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","status":"open"}`
		orphan   = `{"id":"tick-aaa111","title":"Task","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","status":"open","parent":"tick-ffffff"}`
		depCycle = `{"id":"tick-aaa111","title":"Task A","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","status":"open","blocked_by":["tick-bbb222"]}
{"id":"tick-bbb222","title":"Task B","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","status":"open","blocked_by":["tick-aaa111"]}`
		doneParent = `{"id":"tick-aaa111","title":"Parent","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","status":"done"}
{"id":"tick-bbb222","title":"Child","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","status":"open","parent":"tick-aaa111"}`
		orphanAndDoneParent = doneParent + "\n" + `{"id":"tick-ccc333","title":"Orphan","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","status":"open","parent":"tick-ffffff"}`
		orphanTaskLines     = "✗ Orphaned parents: tick-aaa111 references non-existent parent tick-ffffff\n  → Manual fix required\n"
		depCycleLines       = "✗ Dependency cycles: tick-aaa111 → tick-bbb222 → tick-aaa111\n  → Manual fix required\n"
		syntaxLines         = "✗ JSONL syntax: line 1: not valid JSON: not valid json\n  → Manual fix required\n"
	)
	mixed := "not valid json\n" + badID + "\n" + duplicates
	mixedLines := map[string]string{
		"JSONL syntax":  syntaxLines,
		"ID format":     "✗ ID format: line 2: ID \"bad-id\" is not tick- and 6 hex characters\n  → Manual fix required\n",
		"ID uniqueness": "✗ ID uniqueness: Duplicate ID tick-bbb222: line 3 (tick-bbb222), line 4 (tick-bbb222)\n  → Manual fix required\n",
	}
	withStaleCache := func(lines map[string]string, suggestion string) map[string]string {
		all := maps.Clone(lines)
		all["Cache"] = "✗ Cache: cache.db is stale: its hash doesn't match tasks.jsonl\n  → " + suggestion + "\n"
		return all
	}
	tests := []struct {
		name     string
		seed     func(t *testing.T, content string) (string, string)
		content  string
		wantOut  string
		wantCode int
	}{
		{"it passes every check on one healthy task", setupDoctorProjectWithContent, task1, healthyReport, 0},
		{"it passes every check on a store with parents and done tasks", setupDoctorProjectWithContent, healthyAllChecksContent(), healthyReport, 0},
		{"it fails only the JSONL syntax check on a line that is no JSON", setupDoctorProjectWithContent, "not valid json",
			doctorReport("1 issue found.", map[string]string{"JSONL syntax": syntaxLines}), 1},
		{"it fails only the ID format check on a malformed ID", setupDoctorProjectWithContent, badID,
			doctorReport("1 issue found.", map[string]string{"ID format": badIDLines}), 1},
		{"it fails only the ID uniqueness check on a shared ID", setupDoctorProjectWithContent, `{"id":"tick-aaa111","title":"Test1","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","status":"open"}
{"id":"tick-aaa111","title":"Test2","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","status":"open"}`,
			doctorReport("1 issue found.", map[string]string{"ID uniqueness": "✗ ID uniqueness: Duplicate ID tick-aaa111: line 1 (tick-aaa111), line 2 (tick-aaa111)\n  → Manual fix required\n"}), 1},
		{"it fails the syntax, ID format and ID uniqueness checks together, counting each", setupDoctorProjectWithContent, mixed,
			doctorReport("3 issues found.", mixedLines), 1},
		{"it fails the cache check beside the syntax, ID format and ID uniqueness checks", setupDoctorProjectWithContentStale, mixed,
			doctorReport("4 issues found.", withStaleCache(mixedLines, "Fix the tasks.jsonl lines the JSONL syntax check names, then run tick doctor again")), 1},
		{"it fails only the cache check on a stale cache", setupDoctorProjectWithContentStale, task1,
			doctorReport("1 issue found.", map[string]string{"Cache": staleCacheLines}), 1},
		{"it runs every check after the cache check fails", setupDoctorProjectWithContentStale, healthyAllChecksContent(),
			doctorReport("1 issue found.", map[string]string{"Cache": staleCacheLines}), 1},
		{"it fails only the orphaned parents check on a missing parent", setupDoctorProjectWithContent, orphan,
			doctorReport("1 issue found.", map[string]string{"Orphaned parents": orphanTaskLines}), 1},
		{"it fails only the orphaned dependencies check on a missing blocker", setupDoctorProjectWithContent, `{"id":"tick-aaa111","title":"Task","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","status":"open","blocked_by":["tick-ffffff"]}`,
			doctorReport("1 issue found.", map[string]string{"Orphaned dependencies": "✗ Orphaned dependencies: tick-aaa111 depends on non-existent task tick-ffffff\n  → Manual fix required\n"}), 1},
		{"it fails only the self-referential dependencies check on a task blocking itself", setupDoctorProjectWithContent, `{"id":"tick-aaa111","title":"Task","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","status":"open","blocked_by":["tick-aaa111"]}`,
			doctorReport("1 issue found.", map[string]string{"Self-referential dependencies": "✗ Self-referential dependencies: tick-aaa111 depends on itself\n  → Manual fix required\n"}), 1},
		{"it fails only the dependency cycles check on two tasks blocking each other", setupDoctorProjectWithContent, depCycle,
			doctorReport("1 issue found.", map[string]string{"Dependency cycles": depCycleLines}), 1},
		{"it fails only the child blocked by parent check on a child its parent blocks", setupDoctorProjectWithContent, `{"id":"tick-aaa111","title":"Parent","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","status":"open"}
{"id":"tick-bbb222","title":"Child","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","status":"open","parent":"tick-aaa111","blocked_by":["tick-aaa111"]}`,
			doctorReport("1 issue found.", map[string]string{"Child blocked by parent": "✗ Child blocked by parent: tick-bbb222 is blocked by its parent tick-aaa111\n" +
				"  → Manual fix required: a parent is ready only once its children are done, so neither task can start\n"}), 1},
		{"it fails only the parent cycles check on two tasks parenting each other", setupDoctorProjectWithContent, `{"id":"tick-aaa111","title":"A","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","status":"open","parent":"tick-bbb222"}
{"id":"tick-bbb222","title":"B","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","status":"open","parent":"tick-aaa111"}`,
			doctorReport("1 issue found.", map[string]string{"Parent cycles": "✗ Parent cycles: tick-aaa111 → tick-bbb222 → tick-aaa111\n  → Manual fix required\n"}), 1},
		{"it fails only the priority values check on a priority outside 0 to 4", setupDoctorProjectWithContent, `{"id":"tick-aaa111","title":"A","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","status":"open","priority":9}`,
			doctorReport("1 issue found.", map[string]string{"Priority values": "✗ Priority values: line 1 (tick-aaa111) has priority 9\n  → Correct the priority to an integer from 0 to 4\n"}), 1},
		{"it fails only the type values check on a type outside the four", setupDoctorProjectWithContent, `{"id":"tick-aaa111","title":"A","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","status":"open","type":"epic"}`,
			doctorReport("1 issue found.", map[string]string{"Type values": "✗ Type values: line 1 (tick-aaa111) has type \"epic\"\n  → Correct the type to bug, feature, task or chore, or remove it\n"}), 1},
		{"it warns only on a done parent with an open child, and exits 0", setupDoctorProjectWithContent, doneParent,
			doctorReport("1 issue found.", map[string]string{"Parent done with open children": doneParentLines}), 0},
		{"it fails an error check and warns together, counting both", setupDoctorProjectWithContent, orphanAndDoneParent,
			doctorReport("2 issues found.", map[string]string{"Orphaned parents": orphanLines, "Parent done with open children": doneParentLines}), 1},
		{"it fails the cache check beside the orphaned parents check", setupDoctorProjectWithContentStale, orphan,
			doctorReport("2 issues found.", map[string]string{"Cache": staleCacheLines, "Orphaned parents": orphanTaskLines}), 1},
		{"it fails the ID uniqueness check beside the dependency cycles check", setupDoctorProjectWithContent, depCycle + "\n" + `{"id":"tick-aaa111","title":"Dup","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","status":"open"}`,
			doctorReport("2 issues found.", map[string]string{"ID uniqueness": "✗ ID uniqueness: Duplicate ID tick-aaa111: line 1 (tick-aaa111), line 3 (tick-aaa111)\n  → Manual fix required\n", "Dependency cycles": depCycleLines}), 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir, _ := tt.seed(t, tt.content)

			stdout, stderr, exitCode := runTick(t, dir, "doctor")

			if stdout != tt.wantOut {
				t.Errorf("doctor over %q stdout = %q, want %q", tt.content, stdout, tt.wantOut)
			}
			if exitCode != tt.wantCode {
				t.Errorf("doctor over %q exit code = %d, want %d; stderr = %q", tt.content, exitCode, tt.wantCode, stderr)
			}
		})
	}
}

func healthyAllChecksContent() string {
	return `{"id":"tick-aaa111","title":"Parent","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","status":"open"}
{"id":"tick-bbb222","title":"Child","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","status":"open","parent":"tick-aaa111"}
{"id":"tick-ccc333","title":"Independent","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","status":"done"}`
}

func TestDoctorSeqRoom(t *testing.T) {
	content := `{"id":"tick-aaa111","title":"Top","status":"open","priority":2,"seq":` + strconv.Itoa(math.MaxInt-1) + `,"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}` + "\n" +
		`{"id":"tick-bbb222","title":"Unnumbered","status":"open","priority":2,"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}` + "\n"
	noRoomLines := fmt.Sprintf("✗ Sequence room: seq %d on task tick-aaa111 leaves no sequence for the tasks stored without one\n", math.MaxInt-1) +
		"  → Lower that seq in tasks.jsonl, or give each task without one a seq of its own\n"

	t.Run("it names the task whose sequence leaves none for the unnumbered tasks, and exits 1", func(t *testing.T) {
		dir, _ := setupDoctorProjectWithContent(t, content)

		stdout, stderr, exitCode := runTick(t, dir, "doctor")

		if exitCode != 1 {
			t.Errorf("doctor exit code = %d, want 1; stderr = %q", exitCode, stderr)
		}
		if want := doctorReport("1 issue found.", map[string]string{"Sequence room": noRoomLines}); stdout != want {
			t.Errorf("doctor stdout = %q, want %q", stdout, want)
		}
	})

	t.Run("it does not advise a rebuild the store would refuse", func(t *testing.T) {
		dir, _ := setupDoctorProjectWithContentStale(t, content)

		stdout, _, _ := runTick(t, dir, "doctor")

		want := doctorReport("2 issues found.", map[string]string{
			"Cache": "✗ Cache: cache.db is stale: its hash doesn't match tasks.jsonl\n" +
				"  → Fix the seq the Sequence room check names, then run tick doctor again\n",
			"Sequence room": noRoomLines,
		})
		if stdout != want {
			t.Errorf("doctor stdout = %q, want %q", stdout, want)
		}
	})

	t.Run("it points at the shared ID before the seq, as the store refuses the ID first", func(t *testing.T) {
		shared := content + `{"id":"tick-bbb222","title":"Again","status":"open","priority":2,"created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z"}` + "\n"
		dir, _ := setupDoctorProjectWithContentStale(t, shared)

		stdout, _, _ := runTick(t, dir, "doctor")

		assertCacheReport(t, stdout, "✗ Cache: "+staleCacheDetails, "Fix the IDs the ID uniqueness check names, then run tick doctor again")
		wantStderr := "Error: could not parse tasks.jsonl: duplicate ID tick-bbb222 on lines 2 and 3\n"
		if _, stderr, code := runTick(t, dir, "rebuild"); code != 1 || stderr != wantStderr {
			t.Errorf("rebuild = (exit %d, stderr %q), want (exit 1, stderr %q)", code, stderr, wantStderr)
		}
	})
}

func TestDoctorDuplicateSequence(t *testing.T) {
	t.Run("it warns on two records sharing a sequence and exits 0", func(t *testing.T) {
		content := `{"id":"tick-aaa111","title":"First","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","status":"open","seq":3}
{"id":"tick-bbb222","title":"Second","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","status":"open","seq":3}`
		dir, _ := setupDoctorProjectWithContent(t, content)

		stdout, stderr, exitCode := runTick(t, dir, "doctor")

		if exitCode != 0 {
			t.Errorf("doctor exit code = %d, want 0; stderr = %q", exitCode, stderr)
		}
		want := doctorReport("1 issue found.", map[string]string{
			"Sequence uniqueness": "✗ Sequence uniqueness: Duplicate sequence 3: line 1 (tick-aaa111), line 2 (tick-bbb222)\n" +
				"  → Edit the seq values in tasks.jsonl so they differ\n",
		})
		if stdout != want {
			t.Errorf("doctor stdout = %q, want %q", stdout, want)
		}
	})

	t.Run("it passes the sequence check alongside every other check when sequences are distinct", func(t *testing.T) {
		content := `{"id":"tick-aaa111","title":"First","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","status":"open","seq":1}
{"id":"tick-bbb222","title":"Second","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","status":"open","seq":2}
{"id":"tick-ccc333","title":"Third","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","status":"done","seq":3}`
		dir, _ := setupDoctorProjectWithContent(t, content)

		if stdout := runTickOK(t, dir, "doctor"); stdout != healthyReport {
			t.Errorf("doctor stdout = %q, want %q", stdout, healthyReport)
		}
	})

	t.Run("it passes the sequence check on records predating the field", func(t *testing.T) {
		dir, _ := setupDoctorProjectWithContent(t, healthyAllChecksContent())

		if stdout := runTickOK(t, dir, "doctor"); stdout != healthyReport {
			t.Errorf("doctor stdout = %q, want %q", stdout, healthyReport)
		}
	})

	t.Run("it reports no duplicate once a merge-shaped file has been written", func(t *testing.T) {
		dir, tickDir := setupRawProject(t, jsonlOf(mergeShapeLines(t)...))

		runTickOK(t, dir, "update", mergeA, "--title", "a renamed")

		records := rawRecords(t, tickDir)
		if len(records) != len(mergeShapeSeqs) {
			t.Fatalf("tasks.jsonl carries %d records, want %d", len(records), len(mergeShapeSeqs))
		}
		for _, record := range records {
			if want := mergeShapeSeqs[record.ID]; record.Seq != want {
				t.Errorf("stored seq for %s = %d, want %d", record.ID, record.Seq, want)
			}
		}
		assertUniqueSeqs(t, records)

		if stdout := runTickOK(t, dir, "doctor"); stdout != healthyReport {
			t.Errorf("doctor stdout = %q, want %q", stdout, healthyReport)
		}
	})
}

// doctorRun is what one run of tick doctor printed and its exit code.
type doctorRun struct {
	stdout, stderr string
	code           int
}

func TestDoctorWaitsForAWriteUnderWayAndJudgesWhatItLeaves(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const written = `{"id":"tick-aaa111","title":"Written","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","status":"open"}`
		dir, tickDir := setupDoctorProjectWithContent(t, `{"id":"tick-aaa111","title":"Before","created":"2026-01-19T10:00:00Z","updated":"2026-01-19T10:00:00Z","status":"open"}`)
		// A write holds the lock, tasks.jsonl written and cache.db not yet.
		writer := flock.New(filepath.Join(tickDir, "lock"))
		if err := writer.Lock(); err != nil {
			t.Fatalf("hold the exclusive lock: %v", err)
		}
		t.Cleanup(func() { _ = writer.Unlock() })
		if err := os.WriteFile(filepath.Join(tickDir, "tasks.jsonl"), []byte(written), 0o644); err != nil {
			t.Fatalf("write tasks.jsonl: %v", err)
		}
		app := newTestApp(t, inDir(dir))
		done := make(chan doctorRun, 1)
		go func() {
			stdout, stderr, code := app.runIn(t.Context(), "doctor")
			done <- doctorRun{stdout: stdout, stderr: stderr, code: code}
		}()

		synctest.Wait()
		select {
		case r := <-done:
			t.Fatalf("tick doctor reported while a write held the lock: exit %d, stdout %q; want it to wait", r.code, r.stdout)
		default:
		}
		h := sha256.Sum256([]byte(written))
		storagetest.WriteStampedEmptyCache(t, filepath.Join(tickDir, "cache.db"), storage.CacheStamp{
			Hash:          hex.EncodeToString(h[:]),
			SchemaVersion: storage.CurrentSchemaVersion(),
		})
		if err := writer.Unlock(); err != nil {
			t.Fatalf("end the write: %v", err)
		}
		r := <-done

		if r.code != 0 || r.stdout != healthyReport || r.stderr != "" {
			t.Errorf("tick doctor after the write = exit %d, stdout %q, stderr %q; want exit 0 and %q", r.code, r.stdout, r.stderr, healthyReport)
		}
	})
}

func TestDoctorFailsAsAReadDoesOnALockHeldPastTheLimit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		dir, tickDir := setupDoctorProject(t)
		writer := flock.New(filepath.Join(tickDir, "lock"))
		if err := writer.Lock(); err != nil {
			t.Fatalf("hold the exclusive lock: %v", err)
		}
		t.Cleanup(func() { _ = writer.Unlock() })

		stdout, stderr, code := runTick(t, dir, "doctor")

		if want := "Error: could not acquire lock on .tick/lock: another process may be using tick\n"; code != 1 || stdout != "" || stderr != want {
			t.Errorf("tick doctor beside a held lock = exit %d, stdout %q, stderr %q; want exit 1, no report and %q", code, stdout, stderr, want)
		}
	})
}
