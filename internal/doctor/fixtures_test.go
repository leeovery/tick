package doctor

import (
	"testing"

	"github.com/leeovery/tick/internal/storage"
	"github.com/leeovery/tick/internal/task"
)

// storedJSONL is tasks as the store writes them to tasks.jsonl, a line each.
func storedJSONL(t *testing.T, tasks ...task.Task) string {
	t.Helper()
	data, err := storage.MarshalJSONL(tasks)
	if err != nil {
		t.Fatalf("MarshalJSONL(%v) error = %v", tasks, err)
	}
	return string(data)
}
