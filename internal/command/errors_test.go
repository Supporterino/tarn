package command

import (
	"context"
	"errors"
	"testing"
)

func TestCombinedErrorMessage(t *testing.T) {
	tests := []struct {
		name string
		in   Result
		want string
	}{
		{"scenario: stderr present", Result{Stderr: []byte("cannot open 'tank/x': dataset does not exist\n"), ExitCode: 1}, "cannot open 'tank/x': dataset does not exist (exit code 1)"},
		{"scenario: stderr empty", Result{Stderr: []byte("  \n"), ExitCode: 2}, "exit code 2"},
		{"nil stderr", Result{ExitCode: 3}, "exit code 3"},
		{"negative code", Result{ExitCode: -1}, "exit code -1"},
		{"stdout ignored", Result{Stdout: []byte("out"), Stderr: []byte(" boom "), ExitCode: 1}, "boom (exit code 1)"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := CombinedErrorMessage(tc.in); got != tc.want {
				t.Errorf("CombinedErrorMessage(%+v) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

// Ported from src/utils/zfs.js zfsErrorStr and the reject({code, stdout, stderr}) shape.
func TestExitErrorError(t *testing.T) {
	res := Result{Stderr: []byte("boom\n"), ExitCode: 1}
	tests := []struct {
		name string
		err  *ExitError
		want string
	}{
		{"plain exit", &ExitError{Result: res}, "boom (exit code 1)"},
		{"timeout", &ExitError{Result: res, TimedOut: true, Err: ErrTimeout}, "Process killed due to timeout."},
		{"cancelled", &ExitError{Result: res, Err: context.Canceled}, "process killed: context canceled"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.err.Error(); got != tc.want {
				t.Errorf("(%+v).Error() = %q, want %q", tc.err, got, tc.want)
			}
		})
	}
}

func TestExitErrorUnwrap(t *testing.T) {
	tests := []struct {
		name   string
		err    error
		target error
		want   bool
	}{
		{"timeout", &ExitError{TimedOut: true, Err: ErrTimeout}, ErrTimeout, true},
		{"cancelled", &ExitError{Err: context.Canceled}, context.Canceled, true},
		{"plain exit", &ExitError{}, ErrTimeout, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := errors.Is(tc.err, tc.target); got != tc.want {
				t.Errorf("errors.Is(%v, %v) = %v, want %v", tc.err, tc.target, got, tc.want)
			}
		})
	}
	if got := (&ExitError{}).Unwrap(); got != nil {
		t.Errorf("Unwrap() of plain exit = %v, want nil", got)
	}
}
