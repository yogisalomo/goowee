package runtime

import "testing"

type keyWithAny struct {
	name string
	key  any
}

// TestComparable covers the dynamic cases, including the router's and
// ShowElse's key shape with no app key: a struct whose interface field is
// nil. TinyGo's reflect.Value.Comparable gets that one wrong (#224); run
// `tinygo test -target wasm ./internal/runtime` to check it there.
func TestComparable(t *testing.T) {
	cases := []struct {
		name string
		v    any
		want bool
	}{
		{"nil", nil, true},
		{"string", "x", true},
		{"int", 3, true},
		{"pointer", new(int), true},
		{"slice", []int{1}, false},
		{"map", map[string]int{}, false},
		{"func", func() {}, false},
		{"struct, nil interface field", keyWithAny{"p", nil}, true},
		{"struct, string in interface field", keyWithAny{"p", "x"}, true},
		{"struct, slice in interface field", keyWithAny{"p", []int{1}}, false},
		{"nested, nil at the bottom", keyWithAny{"p", keyWithAny{"q", nil}}, true},
		{"nested, slice at the bottom", keyWithAny{"p", keyWithAny{"q", []int{}}}, false},
		{"array of ints", [3]int{1, 2, 3}, true},
		{"array of any", [2]any{1, nil}, true},
		{"array of any with a map", [2]any{1, map[int]int{}}, false},
		{"array of structs", [1]keyWithAny{{"p", nil}}, true},
	}
	for _, c := range cases {
		if got := Comparable(c.v); got != c.want {
			t.Errorf("%s: Comparable = %v, want %v", c.name, got, c.want)
		}
	}
	if !SafeEqual(keyWithAny{"p", nil}, keyWithAny{"p", nil}) {
		t.Error("SafeEqual of two equal keys with a nil interface field = false")
	}
}
