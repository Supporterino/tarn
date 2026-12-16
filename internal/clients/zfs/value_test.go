package zfs

import "testing"

func TestTypedValues(t *testing.T) {
	type pair[T any] struct {
		v  T
		ok bool
	}
	tests := []struct {
		in    string
		isSet bool
		i     pair[int64]
		b     pair[bool]
	}{
		{"1073741824", true, pair[int64]{1073741824, true}, pair[bool]{}},
		{"-", false, pair[int64]{}, pair[bool]{}},
		{"", false, pair[int64]{}, pair[bool]{}},
		{"TRUE", true, pair[int64]{}, pair[bool]{true, true}},
		{"off", true, pair[int64]{}, pair[bool]{false, true}},
		{"yes", true, pair[int64]{}, pair[bool]{true, true}},
		{"No", true, pair[int64]{}, pair[bool]{false, true}},
		{"16K", true, pair[int64]{}, pair[bool]{}},
	}
	for _, tc := range tests {
		t.Run("scenario: Typed values/"+tc.in, func(t *testing.T) {
			v := Value(tc.in)
			if got := v.IsSet(); got != tc.isSet {
				t.Errorf("Value(%q).IsSet() = %v, want %v", tc.in, got, tc.isSet)
			}
			if got := IsPropertyValueSet(tc.in); got != tc.isSet {
				t.Errorf("IsPropertyValueSet(%q) = %v, want %v", tc.in, got, tc.isSet)
			}
			if n, ok := v.Int64(); n != tc.i.v || ok != tc.i.ok {
				t.Errorf("Value(%q).Int64() = %d, %v, want %d, %v", tc.in, n, ok, tc.i.v, tc.i.ok)
			}
			if b, ok := v.Bool(); b != tc.b.v || ok != tc.b.ok {
				t.Errorf("Value(%q).Bool() = %v, %v, want %v, %v", tc.in, b, ok, tc.b.v, tc.b.ok)
			}
		})
	}
}
