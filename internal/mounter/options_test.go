package mounter

import (
	"slices"
	"testing"
)

// scenario: mount option parsing, empty string
func TestParseMountOptions(t *testing.T) {
	tests := []struct {
		in   string
		want []string
	}{
		{"", nil},
		{"rw", []string{"rw"}},
		{"rw,noatime,stripe=4", []string{"rw", "noatime", "stripe=4"}},
	}
	for _, tc := range tests {
		if got := ParseMountOptions(tc.in); !slices.Equal(got, tc.want) {
			t.Errorf("ParseMountOptions(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

// scenario: mount option parsing, present and values
func TestMountOptionQueries(t *testing.T) {
	opts := ParseMountOptions("rw,noatime,stripe=4,x=a=b,empty=")
	tests := []struct {
		name         string
		wantValue    string
		wantHasValue bool
		wantPresent  bool
	}{
		{"noatime", "", false, true},
		{"stripee", "", false, false},
		{"stripe", "4", true, true},
		{"rw", "", false, true},
		{"x", "a", true, true},
		{"ro", "", false, false},
		{"empty", "", true, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := MountOptionPresent(opts, tc.name); got != tc.wantPresent {
				t.Errorf("MountOptionPresent(%q) = %v, want %v", tc.name, got, tc.wantPresent)
			}
			v, hasValue, present := MountOptionValue(opts, tc.name)
			if v != tc.wantValue || hasValue != tc.wantHasValue || present != tc.wantPresent {
				t.Errorf("MountOptionValue(%q) = (%q, %v, %v), want (%q, %v, %v)",
					tc.name, v, hasValue, present, tc.wantValue, tc.wantHasValue, tc.wantPresent)
			}
		})
	}
}

func TestMountOptionValueFirstMatch(t *testing.T) {
	v, hasValue, present := MountOptionValue([]string{"a=1", "a=2"}, "a")
	if v != "1" || !hasValue || !present {
		t.Errorf("MountOptionValue(a=1,a=2) = (%q, %v, %v), want (\"1\", true, true)", v, hasValue, present)
	}
}
