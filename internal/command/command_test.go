package command

import (
	"context"
	"errors"
	"testing"

	"github.com/google/go-cmp/cmp"
)

type stubRunner func(ctx context.Context, c Cmd) (Result, error)

func (f stubRunner) Run(ctx context.Context, c Cmd) (Result, error) { return f(ctx, c) }

func TestOutput(t *testing.T) {
	failure := &ExitError{Result: Result{Stdout: []byte("partial"), Stderr: []byte("boom"), ExitCode: 1}}
	tests := []struct {
		name    string
		res     Result
		err     error
		wantOut []byte
		wantErr string
	}{
		{"scenario: stdout returned on success", Result{Stdout: []byte("tank\n")}, nil, []byte("tank\n"), ""},
		{"scenario: error returned on failure", failure.Result, failure, []byte("partial"), "boom (exit code 1)"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var got Cmd
			r := stubRunner(func(_ context.Context, c Cmd) (Result, error) {
				got = c
				return tc.res, tc.err
			})
			in := Cmd{Name: "zfs", Args: []string{"list"}}
			out, err := Output(context.Background(), r, in)
			if diff := cmp.Diff(in, got); diff != "" {
				t.Errorf("Output passed Cmd (-want +got):\n%s", diff)
			}
			if diff := cmp.Diff(tc.wantOut, out); diff != "" {
				t.Errorf("Output stdout (-want +got):\n%s", diff)
			}
			if tc.wantErr == "" {
				if err != nil {
					t.Errorf("Output error = %v, want nil", err)
				}
				return
			}
			var ee *ExitError
			if !errors.As(err, &ee) || ee != failure {
				t.Fatalf("Output error = %v, want the same *ExitError", err)
			}
			if ee.Error() != tc.wantErr {
				t.Errorf("Output error text = %q, want %q", ee.Error(), tc.wantErr)
			}
		})
	}
}
