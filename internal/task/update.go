package task

import (
	"slices"
	"time"
)

// UpdateInput is what Update changes a task by: the task, resolved, its new
// fields, checked and trimmed, the tasks it is to block, resolved, and the time
// it is changed. A nil field is left as it is; one pointing at its zero value
// (an empty description, type or parent, or nil tags or refs) clears it.
type UpdateInput struct {
	ID          ID
	Title       *string
	Description *string
	Priority    *Priority
	Type        *Type
	Tags        *[]string
	Refs        *[]string
	Parent      *ID
	Blocks      []ID
	Now         time.Time
}

// Update changes the task in.ID names as in says, and returns the tasks and
// what it did. A new parent must exist; a done one is reopened, a cancelled one
// refused, and a parent the task leaves auto-completes once every child it has
// left is closed. Each task it is to block must exist, and each new dependency
// is checked as ValidateAddDep checks it. Update changes tasks in place, so on
// error the caller discards them, as Store.Mutate does.
func Update(tasks []Task, in UpdateInput) ([]Task, Outcome, error) {
	var out Outcome
	if in.Parent != nil && *in.Parent != "" {
		reopened, err := attachParent(tasks, in.ID, *in.Parent, in.Now)
		if err != nil {
			return nil, Outcome{}, err
		}
		out.Cascades = append(out.Cascades, reopened...)
	}
	if err := ensureExists(tasks, in.Blocks); err != nil {
		return nil, Outcome{}, err
	}
	i, found := Find(tasks, in.ID)
	if !found {
		return nil, Outcome{}, NotFound(in.ID)
	}

	left := tasks[i].Parent
	in.apply(&tasks[i])
	if left != "" && tasks[i].Parent != left {
		completed, err := completeParent(tasks, left, in.Now)
		if err != nil {
			return nil, Outcome{}, err
		}
		out.Cascades = append(out.Cascades, completed...)
	}

	applyBlocks(tasks, in.ID, in.Blocks, in.Now)
	if err := ensureBlocks(tasks, in.ID, in.Blocks); err != nil {
		return nil, Outcome{}, err
	}
	out.Task = tasks[i]
	return tasks, out, nil
}

// apply sets each field in gives on t, and stamps t with in.Now.
func (in UpdateInput) apply(t *Task) {
	if in.Title != nil {
		t.Title = *in.Title
	}
	if in.Description != nil {
		t.Description = *in.Description
	}
	if in.Priority != nil {
		t.Priority = *in.Priority
	}
	if in.Type != nil {
		t.Type = *in.Type
	}
	if in.Tags != nil {
		t.Tags = slices.Clone(*in.Tags)
	}
	if in.Refs != nil {
		t.Refs = slices.Clone(*in.Refs)
	}
	if in.Parent != nil {
		t.Parent = *in.Parent
	}
	t.Updated = in.Now
}
