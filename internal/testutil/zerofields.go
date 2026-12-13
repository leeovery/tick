package testutil

import (
	"fmt"
	"reflect"
)

// ZeroFields returns the path of every exported struct field left at its zero
// value in v, walking into nested structs, pointers and each slice element. An
// every-field fixture that reports none sets each field its mapper must carry,
// so a field added to the type fails until the fixture sets it too.
func ZeroFields(v any) []string {
	var zero []string
	collectZeroFields(reflect.ValueOf(v), reflect.TypeOf(v).Name(), &zero)
	return zero
}

func collectZeroFields(v reflect.Value, path string, zero *[]string) {
	if v.IsZero() {
		*zero = append(*zero, path)
		return
	}
	switch v.Kind() {
	case reflect.Pointer:
		collectZeroFields(v.Elem(), path, zero)
	case reflect.Slice, reflect.Array:
		for i := range v.Len() {
			collectZeroFields(v.Index(i), fmt.Sprintf("%s[%d]", path, i), zero)
		}
	case reflect.Struct:
		for i := range v.NumField() {
			if field := v.Type().Field(i); field.IsExported() {
				collectZeroFields(v.Field(i), path+"."+field.Name, zero)
			}
		}
	}
}
