package cli

import (
	"testing"

	"github.com/leeovery/tick/internal/task"
)

func TestPriorityLabels(t *testing.T) {
	t.Run("it labels every priority from the most urgent to the least", func(t *testing.T) {
		for p := task.PriorityMin; p <= task.PriorityMax; p++ {
			if priorityLabels[p] == "" {
				t.Errorf("priority %d has no label", p)
			}
		}
	})
}
