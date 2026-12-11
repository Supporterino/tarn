package oplock_test

import (
	"fmt"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/Supporterino/tarn/internal/oplock"
)

// TestNewMemoryBackend: the memory backend yields a usable Locker.
func TestNewMemoryBackend(t *testing.T) {
	l, err := oplock.New(oplock.BackendMemory)
	if err != nil || l == nil {
		t.Fatalf("New(%q) = %v, %v, want a Locker and nil error", oplock.BackendMemory, l, err)
	}
	release, err := l.TryLock(t.Context(), "a")
	if err != nil {
		t.Fatalf("TryLock(a) error = %v, want nil", err)
	}
	release()
}

// TestNewUnknownBackend: unimplemented and unknown backends fail with a nil Locker.
func TestNewUnknownBackend(t *testing.T) {
	tests := []struct {
		backend oplock.Backend
		want    string
	}{
		{"kubernetes", `operation lock backend "kubernetes" needs a Kubernetes client; build it with internal/oplock/kube`},
		{"bogus", `unknown operation lock backend "bogus"`},
		{"auto", `unknown operation lock backend "auto"`},
	}
	for _, tc := range tests {
		t.Run(string(tc.backend), func(t *testing.T) {
			l, err := oplock.New(tc.backend)
			if l != nil {
				t.Errorf("New(%q) Locker = %v, want nil", tc.backend, l)
			}
			if err == nil || err.Error() != tc.want {
				t.Errorf("New(%q) error = %v, want %q", tc.backend, err, tc.want)
			}
		})
	}
}

// TestParseBackend covers the "Valid names" and "Invalid name" scenarios.
func TestParseBackend(t *testing.T) {
	tests := []struct {
		in      string
		want    oplock.Backend
		wantErr string
	}{
		{"auto", oplock.BackendAuto, ""},
		{"memory", oplock.BackendMemory, ""},
		{"kubernetes", oplock.BackendKubernetes, ""},
		{"Memory", "", `invalid operation lock backend "Memory" (choices: auto, memory, kubernetes)`},
		{"", "", `invalid operation lock backend "" (choices: auto, memory, kubernetes)`},
		{"etcd", "", `invalid operation lock backend "etcd" (choices: auto, memory, kubernetes)`},
	}
	for _, tc := range tests {
		t.Run(tc.in, func(t *testing.T) {
			got, err := oplock.ParseBackend(tc.in)
			if got != tc.want {
				t.Errorf("ParseBackend(%q) = %q, want %q", tc.in, got, tc.want)
			}
			switch {
			case tc.wantErr == "" && err != nil:
				t.Errorf("ParseBackend(%q) error = %v, want nil", tc.in, err)
			case tc.wantErr != "" && (err == nil || err.Error() != tc.wantErr):
				t.Errorf("ParseBackend(%q) error = %v, want %q", tc.in, err, tc.wantErr)
			}
		})
	}
}

// TestAbortedErrorMessage covers bin/democratic-csi operationLock: ABORTED with the JSON keys.
func TestAbortedErrorMessage(t *testing.T) {
	tests := []struct {
		name string
		keys []string
		want string
	}{
		{"keys", []string{"create_snapshot_name_n1", "volume_id_<v>&1"},
			`operation locked due to in progress operation(s): ["create_snapshot_name_n1","volume_id_<v>&1"]`},
		{"nil keys", nil, `operation locked due to in progress operation(s): []`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := oplock.AbortedError(tc.keys)
			if got := status.Code(err); got != codes.Aborted {
				t.Errorf("AbortedError(%q) code = %v, want %v", tc.keys, got, codes.Aborted)
			}
			if got := status.Convert(err).Message(); got != tc.want {
				t.Errorf("AbortedError(%q) message = %q, want %q", tc.keys, got, tc.want)
			}
		})
	}
}

func ExampleAbortedError() {
	err := oplock.AbortedError([]string{"volume_id_v1"})
	fmt.Println(status.Code(err), status.Convert(err).Message())
	// Output: Aborted operation locked due to in progress operation(s): ["volume_id_v1"]
}
