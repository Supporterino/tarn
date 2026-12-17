package filesystem

import (
	"context"
	"errors"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/Supporterino/tarn/internal/command"
)

func TestGetInodeInfo(t *testing.T) { // scenario: Inode statistics
	raw := bdFixture(t, "df-i-ext4.txt")
	f := bdNew(t, "", command.Expectation{Argv: []string{"df", "-i", "/mnt/v"}, Result: command.Result{Stdout: []byte(raw)}})
	got, err := f.GetInodeInfo(context.Background(), "/mnt/v")
	want, perr := ParseDfInodes([]byte(raw))
	if perr != nil || err != nil || cmp.Diff(want, got) != "" {
		t.Errorf("GetInodeInfo() = %+v, %v, want %+v, nil", got, err, want)
	}
	f = bdNew(t, "", command.Expectation{Argv: []string{"df", "-i", "/mnt/v"}, Result: command.Result{ExitCode: 1}})
	if _, err := f.GetInodeInfo(context.Background(), "/mnt/v"); err == nil {
		t.Error("GetInodeInfo() error = nil on df failure, want error")
	}
}

func TestGetXfsInfo(t *testing.T) { // scenario: xfs_info errors and command
	ctx := context.Background()
	argv := []string{"xfs_info", "/mnt/v"}
	t.Run("xfs_info argv", func(t *testing.T) {
		raw := bdFixture(t, "xfs_info-loop.txt")
		f := bdNew(t, "", command.Expectation{Argv: argv, Result: command.Result{Stdout: []byte(raw)}})
		got, err := f.GetXfsInfo(ctx, "/mnt/v")
		want, perr := ParseXfsInfo([]byte(raw))
		if perr != nil || err != nil || cmp.Diff(want, got) != "" {
			t.Errorf("GetXfsInfo() = %+v, %v, want %+v, nil", got, err, want)
		}
	})
	t.Run("xfs_info fails", func(t *testing.T) {
		f := bdNew(t, "", command.Expectation{Argv: argv, Result: command.Result{ExitCode: 1}})
		_, err := f.GetXfsInfo(ctx, "/mnt/v")
		var ee *command.ExitError
		if !errors.As(err, &ee) {
			t.Errorf("GetXfsInfo() error = %v, want *command.ExitError", err)
		}
	})
}
