package kube

import (
	"errors"
	"regexp"
	"testing"
)

// TestHolderIdentity covers scenario "Pod name from HOSTNAME" and the hostname fallback.
func TestHolderIdentity(t *testing.T) {
	hostOK := func() (string, error) { return "node-host", nil }
	errHost := errors.New("no hostname")
	hostErr := func() (string, error) { return "", errHost }

	const uuidV7 = `_[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`
	tests := []struct {
		name    string
		env     map[string]string
		host    func() (string, error)
		re      string
		wantErr error
	}{
		{"HOSTNAME", map[string]string{"HOSTNAME": "tarn-controller-5d8f-abcde"}, hostErr, `^tarn-controller-5d8f-abcde` + uuidV7, nil},
		{"hostname fallback", nil, hostOK, `^node-host` + uuidV7, nil},
		{"empty HOSTNAME", map[string]string{"HOSTNAME": ""}, hostOK, `^node-host` + uuidV7, nil},
		{"hostname error", nil, hostErr, "", errHost},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := HolderIdentity(envFrom(tc.env), tc.host)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Errorf("HolderIdentity() error = %v, want %v", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("HolderIdentity() error = %v", err)
			}
			if !regexp.MustCompile(tc.re).MatchString(got) {
				t.Errorf("HolderIdentity() = %q, want match %q", got, tc.re)
			}
		})
	}

	t.Run("fresh uuid per call", func(t *testing.T) {
		env := envFrom(map[string]string{"HOSTNAME": "p"})
		a, _ := HolderIdentity(env, hostOK)
		b, _ := HolderIdentity(env, hostOK)
		if a == b {
			t.Errorf("HolderIdentity() twice = %q both times, want different", a)
		}
	})
}
