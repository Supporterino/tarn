package mounter

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/Supporterino/tarn/internal/command"
)

// listArgv is the argv of ListMounts with the findmnt path as argv[0].
func listArgv(findmnt string) []string {
	return []string{findmnt, "--list", "--output", "source,target,fstype", "-b", "-J"}
}

// testdata/findmnt-list-bind.json is hand-written, not recorded. It has the layout of
// `findmnt --list --output source,target,fstype -b -J` on util-linux 2.37+: a flat
// {"filesystems": [...]} list with lower-case keys.

func TestListMounts(t *testing.T) {
	ctx := context.Background()
	t.Run("bind of a device node", func(t *testing.T) { // scenario: Bind of a device node
		m, fake, _ := newTestMounter(t)
		fake.Expect(command.Expectation{Argv: listArgv("findmnt"), Result: ok(fixture(t, "findmnt-list-bind.json"))})
		got, err := m.ListMounts(ctx)
		if err != nil {
			t.Fatalf("ListMounts() error = %v, want nil", err)
		}
		want := []MountDetails{
			{Source: "/dev/sda1", Target: "/", FsType: "ext4"},
			{Source: "udev", Target: "/dev", FsType: "devtmpfs"},
			{Source: "/dev/sdb", Target: "/var/lib/kubelet/plugins/kubernetes.io/csi/staging/v1", FsType: "ext4"},
			{Source: "udev[/sdc]", Target: "/stage/v2/block_device", FsType: "devtmpfs"},
		}
		if d := cmp.Diff(want, got); d != "" {
			t.Errorf("ListMounts() mismatch (-want +got):\n%s", d)
		}
		if slices.Contains(fake.Calls()[0].Cmd.Args, "--nofsroot") {
			t.Errorf("ListMounts() argv = %v, want no --nofsroot", fake.Calls()[0].Cmd.Args)
		}
	})
	t.Run("empty table", func(t *testing.T) { // scenario: Empty table
		m, fake, _ := newTestMounter(t)
		fake.Expect(command.Expectation{Argv: listArgv("findmnt"), Result: exit(1, "")})
		if got, err := m.ListMounts(ctx); err != nil || len(got) != 0 {
			t.Errorf("ListMounts() = %v, %v, want empty, nil", got, err)
		}
	})
	t.Run("configured findmnt path", func(t *testing.T) {
		m, fake, _ := newTestMounter(t, func(o *Options) { o.Paths = Paths{Findmnt: "/usr/bin/findmnt"} })
		fake.Expect(command.Expectation{Argv: listArgv("/usr/bin/findmnt"), Result: ok(fixture(t, "findmnt-list-bind.json"))})
		if _, err := m.ListMounts(ctx); err != nil {
			t.Errorf("ListMounts() error = %v, want nil", err)
		}
	})
	t.Run("other exit code", func(t *testing.T) {
		m, fake, _ := newTestMounter(t)
		fake.Expect(command.Expectation{Argv: listArgv("findmnt"), Result: exit(2, "boom")})
		var ee *command.ExitError
		if _, err := m.ListMounts(ctx); !errors.As(err, &ee) || ee.Result.ExitCode != 2 {
			t.Errorf("ListMounts() error = %v, want *command.ExitError with exit code 2", err)
		}
	})
	t.Run("timeout", func(t *testing.T) {
		m, fake, _ := newTestMounter(t)
		fake.Expect(command.Expectation{
			Argv: listArgv("findmnt"),
			Err:  &command.ExitError{TimedOut: true, Err: command.ErrTimeout},
		})
		if _, err := m.ListMounts(ctx); !errors.Is(err, command.ErrTimeout) {
			t.Errorf("ListMounts() error = %v, want command.ErrTimeout", err)
		}
	})
	t.Run("invalid json", func(t *testing.T) {
		m, fake, _ := newTestMounter(t)
		fake.Expect(command.Expectation{Argv: listArgv("findmnt"), Result: ok([]byte("not json"))})
		if _, err := m.ListMounts(ctx); err == nil {
			t.Error("ListMounts() error = nil, want error")
		}
	})
}
