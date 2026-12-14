package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/leeovery/tick/internal/storage"
	"github.com/leeovery/tick/internal/task"
)

// parseListFlags parses list-specific flags from flagArgs.
// Returns the parsed filter, --parent's value as typed, and an error if
// validation fails.
// list takes no positional argument; validateCommandLine refuses one before parsing.
func parseListFlags(flagArgs, _ []string) (f storage.ListFilter, parent string, err error) {
	var status, taskType string
	var ready, blocked bool
	s := newFlagScanner(commandFlags["list"], flagArgs)
	for s.next() {
		switch s.name {
		case "--ready":
			ready = true
		case "--blocked":
			blocked = true
		case "--status":
			status = s.value
		case "--priority":
			p, err := task.ParsePriority(s.value)
			if err != nil {
				return f, "", err
			}
			f.Priority = &p
		case "--parent":
			parent = s.value
		case "--type":
			taskType = task.NormalizeType(s.value)
		case "--tag":
			var group []string
			for p := range strings.SplitSeq(s.value, ",") {
				normalized := task.NormalizeTag(p)
				if normalized == "" {
					continue
				}
				group = append(group, normalized)
			}
			if len(group) > 0 {
				f.TagGroups = append(f.TagGroups, group)
			}
		case "--count":
			c, err := parseOrdinal("count", s.value)
			if err != nil {
				return f, "", err
			}
			f.Count = &c
		}
	}
	if s.err != nil {
		return f, "", s.err
	}

	switch {
	case ready && blocked:
		return f, "", fmt.Errorf("--ready and --blocked are mutually exclusive")
	case ready:
		f.View = storage.ListViewReady
	case blocked:
		f.View = storage.ListViewBlocked
	}

	if status != "" {
		if f.Status, err = task.ParseStatus(status); err != nil {
			return f, "", err
		}
	}

	if taskType != "" {
		if f.Type, err = task.ParseType(taskType); err != nil {
			return f, "", err
		}
	}

	for _, group := range f.TagGroups {
		for _, tag := range group {
			if err := task.ValidateTag(tag); err != nil {
				return f, "", err
			}
		}
	}

	return f, parent, nil
}

// RunList executes the list command: asks the store for the tasks the filter
// selects and outputs them via the Formatter.
func RunList(ctx context.Context, in ListInput) error {
	store, err := openStore(in.Dir, in.Format)
	if err != nil {
		return err
	}
	defer store.Close()

	filter := in.Filter
	if filter.Parent, err = task.ParseParentID(in.Parent); err != nil {
		return err
	}

	tasks, err := store.List(ctx, filter)
	if err != nil {
		return err
	}

	if in.Format.Quiet {
		for _, t := range tasks {
			if err := printLine(in.Stdout, string(t.ID)); err != nil {
				return err
			}
		}
		return nil
	}

	document, err := in.Formatter.FormatTaskList(tasks)
	return printDocument(in.Stdout, document, refusalFix(err, in.asJSON()))
}
