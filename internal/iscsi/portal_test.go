package iscsi

import "testing"

// scenario: ParsePortal forms. Ported from src/utils/iscsi.js parsePortal.
func TestParsePortal(t *testing.T) {
	tests := []struct {
		in      string
		want    Portal
		wantErr bool
	}{
		{in: "10.0.0.1", want: Portal{"10.0.0.1", 3260}},
		{in: "san:3261", want: Portal{"san", 3261}},
		{in: "[fd00::1]:3262", want: Portal{"[fd00::1]", 3262}},
		{in: " [fd00::2] ", want: Portal{"[fd00::2]", 3260}},
		{in: "san:", want: Portal{"san", 3260}},
		{in: "san:3260abc", want: Portal{"san", 3260}},
		{in: "san:abc", wantErr: true},
		{in: "[fd00::1", wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.in, func(t *testing.T) {
			got, err := ParsePortal(tc.in)
			if (err != nil) != tc.wantErr {
				t.Fatalf("ParsePortal(%q) error = %v, wantErr %v", tc.in, err, tc.wantErr)
			}
			if got != tc.want {
				t.Errorf("ParsePortal(%q) = %+v, want %+v", tc.in, got, tc.want)
			}
		})
	}
}

// scenario: Non-numeric port. Ported from src/utils/iscsi.js parsePortal.
func TestParsePortalErrorNamesPortal(t *testing.T) {
	_, err := ParsePortal("san:abc")
	if err == nil || !contains(err.Error(), `"san:abc"`) {
		t.Errorf("ParsePortal(san:abc) error = %v, want it to name the portal", err)
	}
}
