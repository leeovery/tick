package task

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// minPrefixLen is the fewest hex characters a partial ID resolves from.
const minPrefixLen = 3

// ErrIDTooShort is returned by ResolveID for an ID too short to name a task
// whatever tasks hold: fewer than 3 hex characters after any tick- prefix.
var ErrIDTooShort = errors.New("partial ID must be at least 3 hex characters")

// ResolveID resolves an ID as typed, with or without its tick- prefix and in any
// case, to the ID of the one task in tasks it names. The input is read through
// ParseID, and an error quotes it so read. A full ID that names a task resolves
// to it; anything else resolves as a prefix, which must match exactly one task.
func ResolveID(tasks []Task, input string) (ID, error) {
	parsed := ParseID(input)
	hex, _ := strings.CutPrefix(string(parsed), idPrefix)
	if len(hex) < minPrefixLen {
		return "", ErrIDTooShort
	}

	full := ID(idPrefix + hex)
	if len(hex) == 2*idByteLength {
		if _, found := Find(tasks, full); found {
			return full, nil
		}
	}

	var matches []ID
	for i := range tasks {
		if strings.HasPrefix(string(tasks[i].ID), string(full)) && !slices.Contains(matches, tasks[i].ID) {
			matches = append(matches, tasks[i].ID)
		}
	}
	switch len(matches) {
	case 0:
		return "", NotFound(parsed)
	case 1:
		return matches[0], nil
	}
	slices.Sort(matches)
	return "", fmt.Errorf("ambiguous ID %q matches: %s", parsed, strings.Join(idStrings(matches), ", "))
}

// ResolveIDs resolves each of inputs through ResolveID, in order. No inputs
// resolve to nil.
func ResolveIDs(tasks []Task, inputs []string) ([]ID, error) {
	if len(inputs) == 0 {
		return nil, nil
	}
	ids := make([]ID, len(inputs))
	for i, input := range inputs {
		id, err := ResolveID(tasks, input)
		if err != nil {
			return nil, err
		}
		ids[i] = id
	}
	return ids, nil
}
