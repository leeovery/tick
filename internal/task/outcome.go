package task

// Outcome is what a create or an update did: the task as it left it, and the
// status transitions it set off, in the order they happened.
type Outcome struct {
	Task     Task
	Cascades []Cascade
}

// Cascade is a status transition and the transitions it set off, copied as they
// stood when it was made, so it outlives the task slice it was made in.
type Cascade struct {
	Change
	Auto     bool
	Cascaded []Change
}

// Change is one task's move from one status to another: the task's ID, title
// and parent as the move left it, and the statuses it moved between.
type Change struct {
	ID     ID
	Title  string
	Parent ID
	From   Status
	To     Status
}

// NewCascade copies target's transition, as result reports it, and the
// cascades it set off.
func NewCascade(target *Task, result TransitionResult, cascades []CascadeChange) Cascade {
	c := Cascade{
		Change: changeOf(target, result.OldStatus, result.NewStatus),
		Auto:   result.Auto,
	}
	for _, cc := range cascades {
		c.Cascaded = append(c.Cascaded, changeOf(cc.Task, cc.OldStatus, cc.NewStatus))
	}
	return c
}

func changeOf(t *Task, from, to Status) Change {
	return Change{ID: t.ID, Title: t.Title, Parent: t.Parent, From: from, To: to}
}
