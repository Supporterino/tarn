package base

import "testing"

func TestGetMountFlagValue(t *testing.T) {
	// Ported from src/driver/index.js getMountFlagValue.
	tests := []struct {
		name   string
		flags  []string
		flag   string
		want   string
		wantOK bool
	}{
		{"scenario: Last occurrence wins", []string{"username=a", "noatime", "username=b"}, "username", "b", true},
		{"scenario: Truncated at second =", []string{"password=p=q"}, "password", "p", true},
		{"scenario: Empty value", []string{"username="}, "username", "", true},
		{"scenario: Absent", []string{"usernamex=1", "noatime"}, "username", "", false},
		{"nil flags", nil, "username", "", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := GetMountFlagValue(tc.flags, tc.flag)
			if got != tc.want || ok != tc.wantOK {
				t.Errorf("GetMountFlagValue(%v, %q) = %q, %v, want %q, %v", tc.flags, tc.flag, got, ok, tc.want, tc.wantOK)
			}
		})
	}
}
