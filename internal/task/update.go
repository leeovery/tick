package task

import (
	"slices"
	"time"
)

// UpdateInput is what Update changes a task by: the task, as typed, its new
// fields, checked and trimmed, the tasks it is to block, as typed, and the time
// it is changed. A nil field is left as it is; one pointing at its zero value
// (an empty description, type or parent, or nil tags or refs) clears it.
type UpdateInput struct {
	ID          PartialID
	Title       *string
	Description *string
	Priority    *Priority
	Type        *Type
	Tags        *[]string
	Refs        *[]string
	Parent      *PartialID
	Blocks      []PartialID
	Now         time.Time
}

// updateRelations are the tasks an UpdateInput names, resolved. A nil parent
// is left as it is, and one pointing at the empty ID is cleared.
type updateRelations struct {
	id     ID
	parent *ID
	blocks []ID
}

// Update changes the task in.ID names as in says, and returns the new tasks and
// what it did, leaving tasks as they were. The tasks in names are resolved
// through ResolveID, each named once however often it is given. A new parent
// must be neither the task nor one of its descendants; a cancelled one is
// refused and a done one reopened, and a parent the task leaves auto-completes
// once every child it has left is closed. Each new dependency is checked as
// ValidateAddDep checks it. Every check runs before any task changes.
func Update(tasks []Task, in UpdateInput) ([]Task, Outcome, error) {
	rel, err := in.resolve(tasks)
	if err != nil {
		return nil, Outcome{}, err
	}
	adopting := rel.parent != nil && *rel.parent != ""
	if adopting {
		if err := ensureCanAdopt(tasks, rel.id, *rel.parent); err != nil {
			return nil, Outcome{}, err
		}
	}
	planned := cloneTasks(tasks)
	addBlocks(planned, rel.id, rel.blocks, in.Now)
	if err := ensureBlocks(planned, rel.id, rel.blocks); err != nil {
		return nil, Outcome{}, err
	}

	var out Outcome
	if adopting {
		if out.Cascades, err = reopenParent(planned, *rel.parent, in.Now); err != nil {
			return nil, Outcome{}, err
		}
	}
	i, _ := Find(planned, rel.id)
	left := planned[i].Parent
	in.apply(&planned[i], rel.parent)
	if left != "" && planned[i].Parent != left {
		completed, err := completeParent(planned, left, in.Now)
		if err != nil {
			return nil, Outcome{}, err
		}
		out.Cascades = append(out.Cascades, completed...)
	}
	out.Task = planned[i]
	return planned, out, nil
}

// resolve resolves the tasks in names against tasks: the task, then the new
// parent, then the tasks to block.
func (in UpdateInput) resolve(tasks []Task) (updateRelations, error) {
	var rel updateRelations
	var err error
	if rel.id, err = ResolveID(tasks, in.ID); err != nil {
		return rel, err
	}
	if in.Parent != nil {
		if rel.parent, err = resolveParent(tasks, *in.Parent); err != nil {
			return rel, err
		}
	}
	rel.blocks, err = ResolveIDs(tasks, in.Blocks)
	return rel, err
}

// resolveParent resolves a new parent: the empty PartialID is the empty ID,
// which clears the parent.
func resolveParent(tasks []Task, p PartialID) (*ID, error) {
	if p == "" {
		return new(ID), nil
	}
	id, err := ResolveID(tasks, p)
	if err != nil {
		return nil, err
	}
	return &id, nil
}

// apply sets each field in gives on t, with parent as its parent when given,
// and stamps t with in.Now.
func (in UpdateInput) apply(t *Task, parent *ID) {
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
	if parent != nil {
		t.Parent = *parent
	}
	t.Updated = in.Now
}
