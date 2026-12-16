package zfs

import (
	"slices"
	"testing"
)

func TestFlagsAndProps(t *testing.T) {
	t.Run("scenario: Property values are passed verbatim/sorted one argv element each", func(t *testing.T) {
		got := withProps(nil, map[string]string{"b": "x y=z", "a": ""})
		want := []string{"-o", "a=", "-o", "b=x y=z"}
		if !slices.Equal(got, want) {
			t.Errorf("withProps() = %q, want %q", got, want)
		}
	})
	t.Run("flags keeps order", func(t *testing.T) {
		got := flags([]string{"x"}, flag{true, "-a"}, flag{false, "-b"}, flag{true, "-c"})
		if want := []string{"x", "-a", "-c"}; !slices.Equal(got, want) {
			t.Errorf("flags() = %q, want %q", got, want)
		}
	})
}
