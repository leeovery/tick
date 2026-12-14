package task

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
)

// timestampWant is what a stored timestamp must be, as a load error says it.
const timestampWant = "a timestamp such as 2026-01-15T10:30:00Z"

// decodeStored decodes data, part of a stored task, into v, a pointer to one
// of the package's JSON forms, saying a value of the wrong JSON type in Tick's
// words rather than encoding/json's, whose wording names Go types and changes
// with the toolchain. part names what data is ("" for the task itself, "note"
// or "transition"), so the error can say where the value sits.
func decodeStored(data []byte, v any, part string) error {
	err := json.Unmarshal(data, v)
	typeErr, ok := errors.AsType[*json.UnmarshalTypeError](err)
	if !ok {
		return err
	}
	field, _, _ := strings.Cut(typeErr.Field, ".")
	if field == "" {
		return notAnObject(part)
	}
	return &storedValueError{field: storedField(part, field), want: jsonKind(fieldType(v, field))}
}

// notAnObject is the error for a stored task, or a part of one, that isn't a
// JSON object.
func notAnObject(part string) error {
	if part == "" {
		return errors.New("not a JSON object")
	}
	return &storedValueError{field: "a " + part, want: "a JSON object"}
}

// timestampError is the error for a stored timestamp, key in part, that
// doesn't parse.
func timestampError(part, key string) error {
	return &storedValueError{field: storedField(part, key), want: timestampWant}
}

// storedField names key, a key of part, as a load error says it: bare for the
// task's own keys, "a note's text" for a part's.
func storedField(part, key string) string {
	if part == "" {
		return key
	}
	return "a " + part + "'s " + key
}

// storedValueError is a stored value that doesn't load: field, as storedField
// names it, isn't want.
type storedValueError struct {
	field string
	want  string
}

func (e *storedValueError) Error() string {
	return e.field + " must be " + e.want
}

// fieldType returns the type of the field of *v whose JSON key is key, or nil
// when none has it.
func fieldType(v any, key string) reflect.Type {
	t := reflect.TypeOf(v).Elem()
	for field := range t.Fields() {
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if name == key {
			return field.Type
		}
	}
	return nil
}

// jsonKind says what JSON value a field of type t holds.
func jsonKind(t reflect.Type) string {
	if t == nil {
		return "a value of another type"
	}
	switch t.Kind() {
	case reflect.String:
		return "a string"
	case reflect.Bool:
		return "true or false"
	case reflect.Int:
		return "a whole number"
	case reflect.Slice:
		if t.Elem().Kind() == reflect.String {
			return "a list of strings"
		}
		return "a list"
	default:
		return "a JSON object"
	}
}
