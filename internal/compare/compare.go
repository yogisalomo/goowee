// Package compare decides whether a value can be compared with ==, for
// both core's signal equality and the renderer's keys.
package compare

import "reflect"

// Comparable reports whether v can be used with == (and as a map key) without
// panicking. It inspects the dynamic value, so a struct whose interface field
// holds a slice is correctly reported as uncomparable.
//
// It walks the value itself rather than calling reflect.Value.Comparable:
// TinyGo's reports a struct whose interface field is nil as uncomparable,
// which is the shape of the router's and ShowElse's keys when the app set
// none (#224).
func Comparable(v any) bool {
	if v == nil {
		return true
	}
	return comparable(reflect.ValueOf(v))
}

func comparable(v reflect.Value) bool {
	switch v.Kind() {
	case reflect.Slice, reflect.Map, reflect.Func:
		return false
	case reflect.Interface:
		return v.IsNil() || comparable(v.Elem())
	case reflect.Struct:
		for i := range v.NumField() {
			if !comparable(v.Field(i)) {
				return false
			}
		}
		return true
	case reflect.Array:
		switch v.Type().Elem().Kind() {
		case reflect.Interface, reflect.Struct, reflect.Array:
			// The elements' dynamic values decide.
		default:
			return v.Type().Comparable()
		}
		for i := range v.Len() {
			if !comparable(v.Index(i)) {
				return false
			}
		}
		return true
	default:
		return true
	}
}
