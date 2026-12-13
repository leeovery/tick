package task

import (
	"slices"
	"time"
)

// CreateInput is what Create makes a task from: its fields, checked and
// trimmed, the tasks it relates to, resolved, and the time it is made. An empty
// Type or Parent, and nil Tags, Refs, BlockedBy or Blocks, leave the field unset.
type CreateInput struct {
	Title       string
	Description string
	Priority    Priority
	Type        Type
	Tags        []string
	Refs        []string
	Parent      ID
	BlockedBy   []ID
	Blocks      []ID
	Now         time.Time
}

// Create adds an open task made from in to tasks, with a new ID and the next
// creation sequence, and returns the tasks and what it did. The tasks the new
// one relates to must exist; a done parent is reopened, a cancelled one refused,
// and each dependency is checked as ValidateAddDep checks it. Create changes
// tasks in place, so on error the caller discards them, as Store.Mutate does.
func Create(tasks []Task, in CreateInput) ([]Task, Outcome, error) {
	id, err := GenerateID(func(id ID) bool {
		_, found := Find(tasks, id)
		return found
	})
	if err != nil {
		return nil, Outcome{}, err
	}
	if err := ensureExists(tasks, slices.Concat(in.BlockedBy, in.Blocks)); err != nil {
		return nil, Outcome{}, err
	}
	seq, err := NextSeq(tasks)
	if err != nil {
		return nil, Outcome{}, err
	}

	var out Outcome
	if in.Parent != "" {
		if out.Cascades, err = attachParent(tasks, id, in.Parent, in.Now); err != nil {
			return nil, Outcome{}, err
		}
	}
	applyBlocks(tasks, id, in.Blocks, in.Now)
	out.Task = in.task(id, seq)
	tasks = append(tasks, out.Task)

	if err := ensureDeps(tasks, id, in.BlockedBy); err != nil {
		return nil, Outcome{}, err
	}
	if err := ensureBlocks(tasks, id, in.Blocks); err != nil {
		return nil, Outcome{}, err
	}
	return tasks, out, nil
}

// task is the open task in describes, as id with creation sequence seq.
func (in CreateInput) task(id ID, seq int) Task {
	return Task{
		ID:          id,
		Title:       in.Title,
		Status:      StatusOpen,
		Priority:    in.Priority,
		Type:        in.Type,
		Tags:        slices.Clone(in.Tags),
		Refs:        slices.Clone(in.Refs),
		Description: in.Description,
		BlockedBy:   slices.Clone(in.BlockedBy),
		Parent:      in.Parent,
		Seq:         seq,
		Created:     in.Now,
		Updated:     in.Now,
	}
}
