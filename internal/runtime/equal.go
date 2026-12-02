package runtime

import (
	"reflect"

	"github.com/yogisalomo/goowee/core"
)

// SafeEqual reports whether a and b are equal under ==, without ever
// panicking. Values that can't be compared with == (slices, maps, funcs, or
// structs/interfaces holding one) are reported as not equal, so callers treat
// them as changed. Go can recover the runtime panic an uncomparable == raises;
// TinyGo cannot, so it must never be triggered (see ADR-011).
func SafeEqual(a, b any) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	if !Comparable(a) || !Comparable(b) {
		return false
	}
	return a == b
}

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

// TextValue formats a value for a text node exactly as the SSR renderer does
// (fmt's %v), so client and server text agree — Go's float formatting differs
// from JavaScript's (1e+08 vs 100000000) — and a NaN never reaches the JSON
// batch as a float.
func TextValue(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return core.FormatValue(v) // fmt's %v without fmt (#126)
}
