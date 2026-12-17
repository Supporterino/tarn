package filesystem

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Supporterino/tarn/internal/command"
)

func TestRealpath(t *testing.T) {
	ctx := context.Background()
	t.Run("symlink resolved", func(t *testing.T) { // scenario: Symlink resolved
		fake := command.NewFake(t)
		fake.Expect(command.Expectation{
			Argv:   []string{"realpath", "/dev/disk/by-path/ip-1"},
			Result: command.Result{Stdout: []byte("/dev/sdc\n")},
		})
		got, err := New(Options{Runner: fake}).Realpath(ctx, "/dev/disk/by-path/ip-1")
		if err != nil || got != "/dev/sdc" {
			t.Errorf("Realpath() = %q, %v, want /dev/sdc, nil", got, err)
		}
	})
	t.Run("missing path", func(t *testing.T) { // scenario: Missing path
		fake := command.NewFake(t)
		fake.Expect(command.Expectation{
			Argv:   []string{"realpath", "/x"},
			Result: command.Result{Stderr: []byte("realpath: /x: No such file or directory"), ExitCode: 1},
		})
		got, err := New(Options{Runner: fake}).Realpath(ctx, "/x")
		var ee *command.ExitError
		if got != "" || !errors.As(err, &ee) {
			t.Errorf("Realpath() = %q, %v, want empty, *command.ExitError", got, err)
		}
	})
}

func TestPathExists(t *testing.T) { // scenario: Existing and missing paths
	dir := t.TempDir()
	file := filepath.Join(dir, "f")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]bool{file: true, filepath.Join(dir, "missing"): false} {
		if got, err := PathExists(path); err != nil || got != want {
			t.Errorf("PathExists(%q) = %v, %v, want %v, nil", path, got, err, want)
		}
	}
}

func TestIsSymbolicLink(t *testing.T) { // scenario: Symlink detection
	dir := t.TempDir()
	file := filepath.Join(dir, "f")
	link := filepath.Join(dir, "l")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(file, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	for path, want := range map[string]bool{link: true, file: false} {
		if got, err := IsSymbolicLink(path); err != nil || got != want {
			t.Errorf("IsSymbolicLink(%q) = %v, %v, want %v, nil", path, got, err, want)
		}
	}
	if _, err := IsSymbolicLink(filepath.Join(dir, "missing")); err == nil {
		t.Error("IsSymbolicLink(missing) error = nil, want error")
	}
}

func TestPathHelperArgv(t *testing.T) { // scenario: Helper argv
	ctx := context.Background()
	fake := command.NewFake(t, command.Ordered())
	fake.Expect(
		command.Expectation{Argv: []string{"ln", "-s", "/dev/sdb", "/stage/block_device"}},
		command.Expectation{Argv: []string{"mkdir", "-p", "/stage/x"}},
		command.Expectation{Argv: []string{"rmdir", "/stage/x"}},
		command.Expectation{Argv: []string{"ln", "-s", "-f", "/a", "/b"}},
		command.Expectation{Argv: []string{"rm", "-f", "/stage/block_device"}},
		command.Expectation{Argv: []string{"touch", "-a", "/stage/f"}},
	)
	f := New(Options{Runner: fake})
	opts := []string{"-p"}
	for _, err := range []error{
		f.Symlink(ctx, "/dev/sdb", "/stage/block_device", nil),
		f.Mkdir(ctx, "/stage/x", opts),
		f.Rmdir(ctx, "/stage/x", nil),
		f.Symlink(ctx, "/a", "/b", []string{"-f"}),
		f.Rm(ctx, []string{"-f", "/stage/block_device"}),
		f.Touch(ctx, "/stage/f", []string{"-a"}),
	} {
		if err != nil {
			t.Errorf("helper error = %v", err)
		}
	}
	if !slices.Equal(opts, []string{"-p"}) || cap(opts) != 1 {
		t.Errorf("opts = %v, want unchanged", opts)
	}
}

func TestDirnameTrimmed(t *testing.T) { // scenario: Dirname trimmed
	fake := command.NewFake(t)
	fake.Expect(command.Expectation{Argv: []string{"dirname", "/a/b/"}, Result: command.Result{Stdout: []byte("/a\n")}})
	got, err := New(Options{Runner: fake}).Dirname(context.Background(), "/a/b/")
	if err != nil || got != "/a" {
		t.Errorf("Dirname() = %q, %v, want /a, nil", got, err)
	}
}
