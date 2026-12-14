package task

import (
	"slices"
	"testing"
)

// parentsIn is the parentOf AncestorIDs takes, over parents: each task's ID
// to its parent's, "" for none.
func parentsIn(parents map[ID]ID) func(ID) (ID, bool) {
	return func(id ID) (ID, bool) {
		parent, held := parents[id]
		return parent, held
	}
}

func TestAncestorIDs(t *testing.T) {
	tests := []struct {
		name    string
		parents map[ID]ID
		want    []ID
	}{
		{"it yields nothing for a task with no parent", map[ID]ID{"tick-aaa111": ""}, nil},
		{"it yields the chain nearest first", map[ID]ID{"tick-aaa111": "tick-bbb222", "tick-bbb222": "tick-ccc333", "tick-ccc333": ""}, []ID{"tick-bbb222", "tick-ccc333"}},
		{"it ends at a parent no task has", map[ID]ID{"tick-aaa111": "tick-bbb222", "tick-bbb222": "tick-fff999"}, []ID{"tick-bbb222"}},
		{"it ends at a cycle back to the task", map[ID]ID{"tick-aaa111": "tick-bbb222", "tick-bbb222": "tick-aaa111"}, []ID{"tick-bbb222"}},
		{"it ends at a cycle above the task", map[ID]ID{"tick-aaa111": "tick-bbb222", "tick-bbb222": "tick-ccc333", "tick-ccc333": "tick-bbb222"}, []ID{"tick-bbb222", "tick-ccc333"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := slices.Collect(AncestorIDs("tick-aaa111", parentsIn(tt.parents)))

			if !slices.Equal(got, tt.want) {
				t.Errorf("AncestorIDs(tick-aaa111) over %v = %v, want %v", tt.parents, got, tt.want)
			}
		})
	}
}

func TestAncestorIDsStopsWhenItsCallerDoes(t *testing.T) {
	parents := map[ID]ID{"tick-aaa111": "tick-bbb222", "tick-bbb222": "tick-ccc333", "tick-ccc333": ""}

	var got []ID
	for id := range AncestorIDs("tick-aaa111", parentsIn(parents)) {
		got = append(got, id)
		break
	}

	if want := []ID{"tick-bbb222"}; !slices.Equal(got, want) {
		t.Errorf("AncestorIDs(tick-aaa111) up to the first = %v, want %v", got, want)
	}
}
