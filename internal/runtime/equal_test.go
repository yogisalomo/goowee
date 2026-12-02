package runtime

import "testing"

func TestSafeEqualStructWithNilInterface(t *testing.T) {
	type key struct {
		name string
		v    any
	}
	if !SafeEqual(key{"p", nil}, key{"p", nil}) {
		t.Error("SafeEqual of two equal keys with a nil interface field = false")
	}
	if SafeEqual(key{"p", []int{1}}, key{"p", []int{1}}) {
		t.Error("SafeEqual of keys holding slices = true")
	}
}
