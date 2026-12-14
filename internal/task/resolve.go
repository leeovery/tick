package task

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// minPrefixLen is the fewest hex characters a partial ID resolves from.
const minPrefixLen = 3

// ErrIDTooShort is ParsePartialID's refusal of an ID too short to name a task
// whatever the store holds: fewer than 3 hex characters after any tick- prefix.
var ErrIDTooShort = errors.New("partial ID must be at least 3 hex characters")

// PartialID is an ID as typed, whole or the start of one, read through ParseID:
// a word that names a task once ResolveID has looked it up. ParsePartialID is
// the one way to make one from text, and ID.Partial from an ID, so a PartialID
// always carries enough to look up.
type PartialID string

// Partial is id as a PartialID, which resolves back to id over tasks holding
// it, as long as no other task's ID starts with it: so it does for any ID
// ResolveID gave over the same tasks, and any ID GenerateID made.
func (id ID) Partial() PartialID {
	return PartialID(id)
}

// ParsePartialID reads an ID as typed, with or without its tick- prefix and in
// any case, refusing one with fewer than 3 hex characters with ErrIDTooShort.
// It reads no tasks, so it refuses before a store is read or locked.
func ParsePartialID(s string) (PartialID, error) {
	parsed := ParseID(s)
	if len(hexOf(parsed)) < minPrefixLen {
		return "", ErrIDTooShort
	}
	return PartialID(parsed), nil
}

// ParsePartialIDs reads each of values through ParsePartialID, in order. No
// values read as nil.
func ParsePartialIDs(values []string) ([]PartialID, error) {
	if len(values) == 0 {
		return nil, nil
	}
	ids := make([]PartialID, len(values))
	for i, v := range values {
		id, err := ParsePartialID(v)
		if err != nil {
			return nil, err
		}
		ids[i] = id
	}
	return ids, nil
}

// ParseParentID reads a parent as typed: the empty word names no parent, and
// any other is read through ParsePartialID.
func ParseParentID(s string) (PartialID, error) {
	if s == "" {
		return "", nil
	}
	return ParsePartialID(s)
}

// ResolveID resolves p to the ID of the one task in tasks it names, quoting p
// in its error when it names none or several. A full ID that names a task
// resolves to it; anything else resolves as the literal start of an ID, which
// must match exactly one task.
func ResolveID(tasks []Task, p PartialID) (ID, error) {
	hex := hexOf(ID(p))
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
		return "", NotFound(ID(p))
	case 1:
		return matches[0], nil
	}
	slices.Sort(matches)
	return "", fmt.Errorf("ambiguous ID %q matches: %s", p, strings.Join(idStrings(matches), ", "))
}

// ResolveIDs resolves each of ps through ResolveID, in order, and gives each
// task they name once, at its first mention. No ps resolve to nil.
func ResolveIDs(tasks []Task, ps []PartialID) ([]ID, error) {
	var ids []ID
	for _, p := range ps {
		id, err := ResolveID(tasks, p)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

// hexOf is id with any tick- prefix cut.
func hexOf(id ID) string {
	hex, _ := strings.CutPrefix(string(id), idPrefix)
	return hex
}
