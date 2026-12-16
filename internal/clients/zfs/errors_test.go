package zfs

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Supporterino/tarn/internal/command"
)

func TestErrorType(t *testing.T) {
	t.Run("scenario: Timeout", func(t *testing.T) {
		var err error = &Error{Op: OpDestroy, Err: &command.ExitError{TimedOut: true, Err: command.ErrTimeout}}
		if got, want := err.Error(), "Process killed due to timeout."; got != want {
			t.Errorf("Error() = %q, want %q", got, want)
		}
		if !errors.Is(err, command.ErrTimeout) {
			t.Errorf("errors.Is(err, command.ErrTimeout) = false, want true")
		}
	})
	t.Run("scenario: Start failure", func(t *testing.T) {
		var err error = &Error{Op: OpList, Err: fmt.Errorf("command: start /sbin/zfs: %w", exec.ErrNotFound)}
		if !errors.Is(err, exec.ErrNotFound) {
			t.Errorf("errors.Is(err, exec.ErrNotFound) = false, want true")
		}
		if errors.Is(err, ErrNotExist) {
			t.Errorf("errors.Is(err, ErrNotExist) = true, want false")
		}
	})
	t.Run("scenario: Kind matches its sentinel only", func(t *testing.T) {
		var err error = &Error{Op: OpDestroy, Kind: ErrBusy, Err: errors.New("boom")}
		if !errors.Is(err, ErrBusy) || errors.Is(err, ErrExists) {
			t.Errorf("errors.Is(err, ErrBusy) = %v, errors.Is(err, ErrExists) = %v, want true, false",
				errors.Is(err, ErrBusy), errors.Is(err, ErrExists))
		}
	})
}

func TestClassify(t *testing.T) {
	sentinels := map[string]error{
		"ErrNotExist": ErrNotExist, "ErrExists": ErrExists, "ErrBusy": ErrBusy,
		"ErrHasDependentClones": ErrHasDependentClones, "ErrHasChildren": ErrHasChildren,
		"ErrNotMounted": ErrNotMounted, "unknown": nil,
	}
	files, err := filepath.Glob("testdata/stderr/*.txt")
	if err != nil || len(files) != len(sentinels) {
		t.Fatalf("Glob testdata/stderr = %v, %v; want %d files", files, err, len(sentinels))
	}
	for _, f := range files {
		name := strings.TrimSuffix(filepath.Base(f), ".txt")
		t.Run("scenario: Recorded stderr table/"+name, func(t *testing.T) {
			want, ok := sentinels[name]
			if !ok {
				t.Fatalf("fixture %s has no sentinel mapping", name)
			}
			raw, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			var lines []string
			for _, l := range strings.Split(string(raw), "\n") {
				if !strings.HasPrefix(l, "#") {
					lines = append(lines, l)
				}
			}
			if got := Classify(strings.Join(lines, "\n")); !errors.Is(got, want) {
				t.Errorf("Classify(%s) = %v, want %v", name, got, want)
			}
		})
	}
	inline := []struct {
		name   string
		stderr string
		want   error
	}{
		{"snapshot with clones", "cannot destroy 'tank/a@s': snapshot has dependent clones\nuse '-R' to destroy the following datasets:\ntank/b", ErrHasDependentClones},
		{"receive destination exists", "cannot receive new filesystem stream: destination 'tank/b' exists", ErrExists},
		{"no snapshots to destroy", "could not find any snapshots to destroy; check snapshot names.", ErrNotExist},
		{"umount busy", "umount: /x: target is busy.", ErrBusy},
		{"not a mountpoint", "not a mountpoint", ErrNotMounted},
		{"empty", "", nil},
	}
	for _, tc := range inline {
		t.Run("scenario: "+tc.name, func(t *testing.T) {
			if got := Classify(tc.stderr); !errors.Is(got, tc.want) {
				t.Errorf("Classify(%q) = %v, want %v", tc.stderr, got, tc.want)
			}
		})
	}
}

func TestIdempotentTolerates(t *testing.T) {
	tests := []struct {
		name   string
		op     Op
		stderr string
		want   bool
	}{
		{"create existing", OpCreate, "cannot create 'tank/a': dataset already exists", true},
		{"create not-exist", OpCreate, "cannot open 'tank/a': dataset does not exist", false},
		{"snapshot existing", OpSnapshot, "cannot create snapshot 'tank/a@s': dataset already exists", true},
		{"clone existing", OpClone, "cannot create 'tank/c': dataset already exists", true},
		{"destroy not-exist", OpDestroy, "cannot open 'tank/a': dataset does not exist", true},
		{"destroy no snapshots", OpDestroy, "could not find any snapshots to destroy; check snapshot names.", true},
		{"destroy busy", OpDestroy, "cannot destroy 'tank/a': dataset is busy", false},
		{"unmount not mounted", OpUnmount, "cannot unmount 'tank/a': not currently mounted", true},
		{"unmount not a mountpoint", OpUnmount, "umount: /x: not a mountpoint", true},
		{"unmount not-exist", OpUnmount, "cannot open 'tank/a': dataset does not exist", true},
		{"promote anything", OpPromote, "cannot create 'tank/a': dataset already exists", false},
	}
	for _, tc := range tests {
		t.Run("scenario: "+tc.name, func(t *testing.T) {
			err := &Error{Op: tc.op, Err: errors.New(tc.stderr)}
			if got := IdempotentTolerates(tc.op, err); got != tc.want {
				t.Errorf("IdempotentTolerates(%q, %q) = %v, want %v", tc.op, tc.stderr, got, tc.want)
			}
		})
	}
	t.Run("scenario: nil error", func(t *testing.T) {
		if IdempotentTolerates(OpCreate, nil) {
			t.Errorf("IdempotentTolerates(create, nil) = true, want false")
		}
	})
}
