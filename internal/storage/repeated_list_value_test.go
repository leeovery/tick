package storage

import (
	"slices"
	"strings"
	"testing"

	"github.com/leeovery/tick/internal/task"
)

func TestParseJSONLDropsRepeatedListValues(t *testing.T) {
	withFields := func(id, fields string) string {
		return strings.Replace(simpleTaskLine(id), `"priority":2`, `"priority":2,`+fields, 1)
	}

	t.Run("it keeps the first of each value in a task's tags, refs and blocked_by, in order", func(t *testing.T) {
		line := withFields("tick-ccc333",
			`"tags":["ui","api","ui","db","api"],"refs":["gh-1","gh-2","gh-1"],"blocked_by":["tick-aaa111","tick-bbb222","tick-aaa111"]`)
		content := simpleTaskLine("tick-aaa111") + "\n" + simpleTaskLine("tick-bbb222") + "\n" + line + "\n"

		tasks, err := ParseJSONL([]byte(content))
		if err != nil {
			t.Fatalf("ParseJSONL returned error: %v", err)
		}

		got := tasks[2]
		if want := []string{"ui", "api", "db"}; !slices.Equal(got.Tags, want) {
			t.Errorf("tags = %v, want %v", got.Tags, want)
		}
		if want := []string{"gh-1", "gh-2"}; !slices.Equal(got.Refs, want) {
			t.Errorf("refs = %v, want %v", got.Refs, want)
		}
		if want := []task.ID{"tick-aaa111", "tick-bbb222"}; !slices.Equal(got.BlockedBy, want) {
			t.Errorf("blocked_by = %v, want %v", got.BlockedBy, want)
		}
	})

	t.Run("it matches values exactly, keeping ones that differ only in case or spacing", func(t *testing.T) {
		line := withFields("tick-aaa111", `"tags":["ui","UI"],"refs":["gh-1"," gh-1"]`)

		tasks, err := ParseJSONL([]byte(line + "\n"))
		if err != nil {
			t.Fatalf("ParseJSONL returned error: %v", err)
		}

		if want := []string{"ui", "UI"}; !slices.Equal(tasks[0].Tags, want) {
			t.Errorf("tags = %v, want %v", tasks[0].Tags, want)
		}
		if want := []string{"gh-1", " gh-1"}; !slices.Equal(tasks[0].Refs, want) {
			t.Errorf("refs = %v, want %v", tasks[0].Refs, want)
		}
	})

	t.Run("it drops a repeated empty value too, since the cache would refuse it", func(t *testing.T) {
		tasks, err := ParseJSONL([]byte(withFields("tick-aaa111", `"tags":["",""]`) + "\n"))
		if err != nil {
			t.Fatalf("ParseJSONL returned error: %v", err)
		}

		if want := []string{""}; !slices.Equal(tasks[0].Tags, want) {
			t.Errorf("tags = %q, want %q", tasks[0].Tags, want)
		}
	})

	t.Run("it leaves lists without a repeat as they are", func(t *testing.T) {
		line := withFields("tick-ccc333", `"tags":["ui","api"],"blocked_by":["tick-aaa111"]`)
		content := simpleTaskLine("tick-aaa111") + "\n" + line + "\n"

		tasks, err := ParseJSONL([]byte(content))
		if err != nil {
			t.Fatalf("ParseJSONL returned error: %v", err)
		}

		if tasks[0].Tags != nil || tasks[0].Refs != nil || tasks[0].BlockedBy != nil {
			t.Errorf("task without lists = %+v, want nil tags, refs and blocked_by", tasks[0])
		}
		if want := []string{"ui", "api"}; !slices.Equal(tasks[1].Tags, want) {
			t.Errorf("tags = %v, want %v", tasks[1].Tags, want)
		}
		if want := []task.ID{"tick-aaa111"}; !slices.Equal(tasks[1].BlockedBy, want) {
			t.Errorf("blocked_by = %v, want %v", tasks[1].BlockedBy, want)
		}
	})

	t.Run("it rebuilds the cache from a line repeating a value in each list", func(t *testing.T) {
		line := withFields("tick-ccc333", `"tags":["x","x"],"refs":["gh-1","gh-1"],"blocked_by":["tick-aaa111","tick-aaa111"]`)
		content := []byte(simpleTaskLine("tick-aaa111") + "\n" + line + "\n")
		tasks, err := ParseJSONL(content)
		if err != nil {
			t.Fatalf("ParseJSONL returned error: %v", err)
		}

		cache, err := newCache(t.Context(), t.TempDir()+"/cache.db")
		if err != nil {
			t.Fatalf("newCache returned error: %v", err)
		}
		defer func() { _ = cache.close() }()

		if err := cache.rebuild(t.Context(), tasks, content); err != nil {
			t.Fatalf("rebuild returned error: %v", err)
		}
	})
}
