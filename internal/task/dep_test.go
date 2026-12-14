package task

import (
	"reflect"
	"slices"
	"testing"
)

func TestAddDepMakesTheTaskBlockedByTheBlocker(t *testing.T) {
	tests := []struct {
		name      string
		in        DepInput
		blockedBy []ID
	}{
		{"it adds the first blocker", DepInput{ID: "tick-aaa111", BlockedBy: "tick-bbb222"}, nil},
		{"it adds the blocker after those the task has", DepInput{ID: "tick-aaa111", BlockedBy: "tick-bbb222"}, []ID{"tick-ccc333"}},
		{"it resolves the task and the blocker as typed", DepInput{ID: "aaa", BlockedBy: "bbb2"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.in.Now = writeAt
			tasks := []Task{
				seeded("tick-aaa111", StatusOpen, blockedBy(tt.blockedBy...)),
				seeded("tick-bbb222", StatusOpen),
				seeded("tick-ccc333", StatusOpen),
			}

			got, dep, err := AddDep(deepCopyTasks(tasks), tt.in)
			if err != nil {
				t.Fatalf("AddDep(%+v) error = %v", tt.in, err)
			}

			if want := (Dep{ID: "tick-aaa111", BlockedBy: "tick-bbb222"}); dep != want {
				t.Errorf("AddDep(%+v) dep = %+v, want %+v", tt.in, dep, want)
			}
			want := seeded("tick-aaa111", StatusOpen, blockedBy(append(slices.Clone(tt.blockedBy), "tick-bbb222")...))
			want.Updated = writeAt
			if wantTasks := []Task{want, tasks[1], tasks[2]}; !reflect.DeepEqual(got, wantTasks) {
				t.Errorf("AddDep(%+v) tasks = %+v, want %+v", tt.in, got, wantTasks)
			}
		})
	}
}

func TestAddDepRefuses(t *testing.T) {
	tasks := []Task{
		seeded("tick-aaa111", StatusOpen, blockedBy("tick-bbb222")),
		seeded("tick-bbb222", StatusOpen),
		seeded("tick-kid001", StatusOpen, childOf("tick-aaa111")),
		seeded("tick-can001", StatusCancelled),
		seeded("tick-dup001", StatusOpen),
		seeded("tick-dup002", StatusOpen),
	}
	tests := []struct {
		name string
		in   DepInput
		want string
	}{
		{"it refuses a task that names none", DepInput{ID: "tick-fff999", BlockedBy: "tick-bbb222"}, `task "tick-fff999" not found`},
		{"it refuses a blocker that names none", DepInput{ID: "tick-aaa111", BlockedBy: "tick-fff999"}, `task "tick-fff999" not found`},
		{"it refuses an ambiguous task", DepInput{ID: "tick-dup", BlockedBy: "tick-bbb222"}, `ambiguous ID "tick-dup" matches: tick-dup001, tick-dup002`},
		{"it refuses a dependency the task has", DepInput{ID: "tick-aaa111", BlockedBy: "tick-bbb222"}, "dependency already exists: tick-aaa111 is already blocked by tick-bbb222"},
		{"it refuses the task as its own blocker", DepInput{ID: "tick-bbb222", BlockedBy: "tick-bbb222"}, "cannot add dependency - creates cycle: tick-bbb222 → tick-bbb222"},
		{"it refuses a cycle", DepInput{ID: "tick-bbb222", BlockedBy: "tick-aaa111"}, "cannot add dependency - creates cycle: tick-bbb222 → tick-aaa111 → tick-bbb222"},
		{"it refuses a child blocked by its parent", DepInput{ID: "tick-kid001", BlockedBy: "tick-aaa111"}, "cannot add dependency - tick-kid001 cannot be blocked by its parent tick-aaa111 (would create unworkable task due to leaf-only ready rule)"},
		{"it refuses a cancelled blocker", DepInput{ID: "tick-aaa111", BlockedBy: "tick-can001"}, "cannot add dependency on cancelled task"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.in.Now = writeAt
			given := deepCopyTasks(tasks)

			_, _, err := AddDep(given, tt.in)

			if err == nil || err.Error() != tt.want {
				t.Errorf("AddDep(%+v) error = %v, want %q", tt.in, err, tt.want)
			}
			if !reflect.DeepEqual(given, tasks) {
				t.Errorf("AddDep(%+v) left tasks %+v after refusing, want %+v", tt.in, given, tasks)
			}
		})
	}
}

func TestRemoveDepFreesTheTaskFromTheBlocker(t *testing.T) {
	tests := []struct {
		name    string
		in      DepInput
		removed ID
		left    []ID
	}{
		{"it removes the first blocker", DepInput{ID: "tick-aaa111", BlockedBy: "tick-bbb222"}, "tick-bbb222", []ID{"tick-ccc333", "tick-ddd444"}},
		{"it removes a middle blocker, keeping the order", DepInput{ID: "tick-aaa111", BlockedBy: "tick-ccc333"}, "tick-ccc333", []ID{"tick-bbb222", "tick-ddd444"}},
		{"it removes the last blocker", DepInput{ID: "tick-aaa111", BlockedBy: "tick-ddd444"}, "tick-ddd444", []ID{"tick-bbb222", "tick-ccc333"}},
		{"it resolves the task and the blocker as typed", DepInput{ID: "aaa1", BlockedBy: "tick-ccc"}, "tick-ccc333", []ID{"tick-bbb222", "tick-ddd444"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.in.Now = writeAt
			tasks := []Task{
				seeded("tick-aaa111", StatusOpen, blockedBy("tick-bbb222", "tick-ccc333", "tick-ddd444")),
				seeded("tick-bbb222", StatusOpen),
				seeded("tick-ccc333", StatusOpen),
				seeded("tick-ddd444", StatusOpen),
			}

			got, dep, err := RemoveDep(deepCopyTasks(tasks), tt.in)
			if err != nil {
				t.Fatalf("RemoveDep(%+v) error = %v", tt.in, err)
			}

			if want := (Dep{ID: "tick-aaa111", BlockedBy: tt.removed}); dep != want {
				t.Errorf("RemoveDep(%+v) dep = %+v, want %+v", tt.in, dep, want)
			}
			want := seeded("tick-aaa111", StatusOpen, blockedBy(tt.left...))
			want.Updated = writeAt
			if wantTasks := append([]Task{want}, tasks[1:]...); !reflect.DeepEqual(got, wantTasks) {
				t.Errorf("RemoveDep(%+v) tasks = %+v, want %+v", tt.in, got, wantTasks)
			}
		})
	}
}

func TestRemoveDepRefuses(t *testing.T) {
	tasks := []Task{
		seeded("tick-aaa111", StatusOpen, blockedBy("tick-bbb222")),
		seeded("tick-bbb222", StatusOpen),
		seeded("tick-ccc333", StatusOpen),
	}
	tests := []struct {
		name string
		in   DepInput
		want string
	}{
		{"it refuses a task that names none", DepInput{ID: "tick-fff999", BlockedBy: "tick-bbb222"}, `task "tick-fff999" not found`},
		{"it refuses a blocker that names none", DepInput{ID: "tick-aaa111", BlockedBy: "tick-fff999"}, `task "tick-fff999" not found`},
		{"it refuses a dependency the task doesn't have", DepInput{ID: "tick-aaa111", BlockedBy: "tick-ccc333"}, "tick-ccc333 is not a dependency of tick-aaa111"},
		{"it refuses the reverse of a dependency", DepInput{ID: "tick-bbb222", BlockedBy: "tick-aaa111"}, "tick-aaa111 is not a dependency of tick-bbb222"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.in.Now = writeAt
			given := deepCopyTasks(tasks)

			_, _, err := RemoveDep(given, tt.in)

			if err == nil || err.Error() != tt.want {
				t.Errorf("RemoveDep(%+v) error = %v, want %q", tt.in, err, tt.want)
			}
			if !reflect.DeepEqual(given, tasks) {
				t.Errorf("RemoveDep(%+v) left tasks %+v after refusing, want %+v", tt.in, given, tasks)
			}
		})
	}
}
