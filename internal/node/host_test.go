package node

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/Supporterino/tarn/internal/command"
	"github.com/Supporterino/tarn/internal/filesystem"
	"github.com/Supporterino/tarn/internal/mounter"
)

// scenario: Compile-time conformance; scenario: Mounter adapters compile
var _ Mounter = (*mounter.Mounter)(nil)

// scenario: Filesystem adapters compile
var _ Filesystem = hostFilesystem{}

func TestHostFilesystemIsDir(t *testing.T) { // scenario: IsDir on a file and a directory
	dir := t.TempDir()
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}
	fsys := newHost(t).FS
	tests := []struct {
		name, path string
		want       bool
	}{
		{"directory", dir, true},
		{"regular file", file, false},
		{"symlink to a directory", link, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := fsys.IsDir(tc.path)
			if err != nil || got != tc.want {
				t.Errorf("IsDir(%q) = %v, %v, want %v, nil", tc.path, got, err, tc.want)
			}
		})
	}
	t.Run("missing path", func(t *testing.T) {
		got, err := fsys.IsDir(filepath.Join(dir, "missing"))
		if err == nil || got {
			t.Errorf("IsDir(missing) = %v, %v, want false and the Lstat error", got, err)
		}
	})
}

func TestHostFilesystemPathExists(t *testing.T) {
	dir := t.TempDir()
	fsys := newHost(t).FS
	for path, want := range map[string]bool{dir: true, filepath.Join(dir, "missing"): false} {
		if got, err := fsys.PathExists(path); err != nil || got != want {
			t.Errorf("PathExists(%q) = %v, %v, want %v, nil", path, got, err, want)
		}
	}
}

func TestHostFilesystemForwards(t *testing.T) { // scenario: Host adapters forward to the wrapped Filesystem
	h := newHost(t)
	h.Fake.Expect(
		command.Expectation{Argv: []string{"mkdir", "-p", "-m", "0750", "/stage"}},
		command.Expectation{Argv: []string{"dirname", "/stage/x"}, Result: command.Result{Stdout: []byte("/stage\n")}},
		command.Expectation{Argv: []string{"realpath", "/dev/sdb"}, Result: command.Result{Stdout: []byte("/dev/sdb\n")}},
		command.Expectation{Argv: []string{"lsblk", "-a", "-b", "-l", "-J", "-O"}, Result: lsblkJSON("/dev/sdb", 10, "", "")},
	)
	ctx := context.Background()
	if err := h.FS.Mkdir(ctx, "/stage", []string{"-p", "-m", "0750"}); err != nil {
		t.Errorf("Mkdir() error = %v, want nil", err)
	}
	if got, err := h.FS.Dirname(ctx, "/stage/x"); err != nil || got != "/stage" {
		t.Errorf("Dirname() = %q, %v, want /stage, nil", got, err)
	}
	if got, err := h.FS.IsBlockDevice(ctx, "/dev/sdb"); err != nil || !got {
		t.Errorf("IsBlockDevice(/dev/sdb) = %v, %v, want true, nil", got, err)
	}
	// host:share is not a path, so no command runs (the strict Fake would fail on one).
	if got, err := h.FS.IsBlockDevice(ctx, "10.0.0.1:/export"); err != nil || got {
		t.Errorf("IsBlockDevice(host:share) = %v, %v, want false, nil", got, err)
	}
}

func TestHostFilesystemForwardsGetDeviceHolders(t *testing.T) { // scenario: Host adapters forward to the wrapped Filesystem
	h := newHost(t, func(o *filesystem.Options) {
		o.Sys = fstest.MapFS{"block/dm-0/holders/dm-1": &fstest.MapFile{Mode: os.ModeDir}}
	})
	h.Fake.Expect(command.Expectation{Argv: []string{"realpath", "/dev/dm-0"}, Result: command.Result{Stdout: []byte("/dev/dm-0\n")}})
	got, err := h.FS.GetDeviceHolders(context.Background(), "/dev/dm-0")
	if want := []string{"/dev/dm-1"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("GetDeviceHolders(/dev/dm-0) = %v, %v, want %v, nil", got, err, want)
	}
}
