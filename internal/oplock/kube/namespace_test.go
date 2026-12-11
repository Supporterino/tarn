package kube

import (
	"io/fs"
	"strings"
	"testing"
)

func envFrom(m map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) { v, ok := m[k]; return v, ok }
}

// TestResolveNamespace covers scenarios "Precedence" and "Nothing available".
func TestResolveNamespace(t *testing.T) {
	file := func(s string) func(string) ([]byte, error) {
		return func(p string) ([]byte, error) {
			if p != namespaceFile {
				t.Errorf("readFile(%q), want %q", p, namespaceFile)
			}
			return []byte(s), nil
		}
	}
	missing := func(string) ([]byte, error) { return nil, fs.ErrNotExist }
	tests := []struct {
		name     string
		env      map[string]string
		readFile func(string) ([]byte, error)
		want     string
		wantErr  bool
	}{
		{"precedence all", map[string]string{"TARN_LOCK_NAMESPACE": "a", "POD_NAMESPACE": "b"}, file("c\n"), "a", false},
		{"pod namespace", map[string]string{"POD_NAMESPACE": "b"}, file("c\n"), "b", false},
		{"empty tarn falls through", map[string]string{"TARN_LOCK_NAMESPACE": "", "POD_NAMESPACE": "b"}, file("c\n"), "b", false},
		{"file only", nil, file("c\n"), "c", false},
		{"blank file", nil, file(" \n"), "", true},
		{"nothing available", nil, missing, "", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ResolveNamespace(envFrom(tc.env), tc.readFile)
			if (err != nil) != tc.wantErr {
				t.Fatalf("ResolveNamespace() error = %v, wantErr %v", err, tc.wantErr)
			}
			if err != nil && (!strings.Contains(err.Error(), "TARN_LOCK_NAMESPACE") || !strings.Contains(err.Error(), "POD_NAMESPACE")) {
				t.Errorf("ResolveNamespace() error = %q, want it to name both variables", err)
			}
			if got != tc.want {
				t.Errorf("ResolveNamespace() = %q, want %q", got, tc.want)
			}
		})
	}
}
