package task

import (
	"errors"
	"fmt"
	"strings"
)

// Type is the kind of work a task is. It's stored, so each value is its stored
// form; the empty string is a task with no type, which ParseType refuses.
type Type string

const (
	// TypeBug is a defect to fix.
	TypeBug Type = "bug"
	// TypeFeature is new behaviour to build.
	TypeFeature Type = "feature"
	// TypeTask is a piece of work that is neither of the others.
	TypeTask Type = "task"
	// TypeChore is upkeep.
	TypeChore Type = "chore"
)

// Types returns the four types a task can carry.
func Types() []Type {
	return []Type{TypeBug, TypeFeature, TypeTask, TypeChore}
}

// ParseType reads a type from its stored form, and refuses any other string,
// the empty string included.
func ParseType(s string) (Type, error) {
	switch typ := Type(s); typ {
	case TypeBug, TypeFeature, TypeTask, TypeChore:
		return typ, nil
	}
	return "", fmt.Errorf("invalid type %q: must be one of %s", s, JoinValues(Types(), ", ", ", "))
}

// NormalizeType trims whitespace and lowercases a type string.
func NormalizeType(typ string) string {
	return strings.ToLower(strings.TrimSpace(typ))
}

// ValidateTypeNotEmpty checks that typ is non-empty, for use when --type flag is provided.
// If empty, the error message directs the user to --clear-type.
func ValidateTypeNotEmpty(typ string) error {
	if typ == "" {
		return errors.New("--type cannot be empty; use --clear-type to remove the type")
	}
	return nil
}
