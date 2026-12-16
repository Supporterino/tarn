package zfs

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"testing"
	"time"

	"github.com/Supporterino/tarn/internal/command"
)

// prefixes are the four exec-path variants: plain, sudo, chroot, both.
var prefixes = []struct {
	name string
	opts Options
	pre  []string
}{
	{"plain", Options{}, nil},
	{"sudo", Options{Sudo: true}, []string{"/usr/bin/sudo", "-n"}},
	{"chroot", Options{Chroot: "/host"}, []string{"/usr/sbin/chroot", "/host"}},
	{"sudo and chroot", Options{Sudo: true, Chroot: "/host"}, []string{"/usr/bin/sudo", "-n", "/usr/sbin/chroot", "/host"}},
}

// argvFor returns pre + tool + args.
func argvFor(pre []string, tool string, args ...string) []string {
	return append(append(slices.Clone(pre), tool), args...)
}

func TestClientDefaults(t *testing.T) {
	ctx := context.Background()
	t.Run("scenario: Client options and defaults/Defaults applied", func(t *testing.T) {
		f := command.NewFake(t)
		f.Expect(command.Expectation{Argv: []string{"/sbin/zfs", "promote", "tank/a"}})
		if err := New(f, Options{}).Promote(ctx, "tank/a"); err != nil {
			t.Fatalf("Promote() error = %v", err)
		}
		c := f.Calls()[0].Cmd
		if c.Timeout != 10*time.Minute || c.Sudo {
			t.Errorf("Cmd{Timeout, Sudo} = {%v, %v}, want {10m, false}", c.Timeout, c.Sudo)
		}
	})
	t.Run("scenario: Client options and defaults/Configured paths kept", func(t *testing.T) {
		f := command.NewFake(t)
		f.Expect(command.Expectation{Argv: []string{"zfs", "promote", "tank/a"}})
		if err := New(f, Options{Paths: Paths{ZFS: "zfs"}}).Promote(ctx, "tank/a"); err != nil {
			t.Fatalf("Promote() error = %v", err)
		}
	})
	for _, tc := range []struct{ in, want time.Duration }{{-1, -1}, {time.Second, time.Second}} {
		t.Run(fmt.Sprintf("timeout %v", tc.in), func(t *testing.T) {
			f := command.NewFake(t)
			f.Expect(command.Expectation{Argv: []string{"/sbin/zfs", "promote", "tank/a"}})
			if err := New(f, Options{Timeout: tc.in}).Promote(ctx, "tank/a"); err != nil {
				t.Fatalf("Promote() error = %v", err)
			}
			if got := f.Calls()[0].Cmd.Timeout; got != tc.want {
				t.Errorf("Cmd.Timeout = %v, want %v", got, tc.want)
			}
		})
	}
	t.Run("custom sudo and chroot paths", func(t *testing.T) {
		c := New(command.NewFake(t), Options{Sudo: true, Chroot: "/h", Paths: Paths{Sudo: "/s", Chroot: "/c", Zpool: "zp"}})
		got := c.command("zp", "list")
		want := []string{"/s", "-n", "/c", "/h", "zp", "list"}
		if all := append([]string{got.Name}, got.Args...); !slices.Equal(all, want) || got.Sudo {
			t.Errorf("command() = %v (Sudo %v), want %v (Sudo false)", all, got.Sudo, want)
		}
	})
}

func TestClientPrefix(t *testing.T) {
	ctx := context.Background()
	for _, p := range prefixes {
		t.Run("scenario: Chroot and sudo prefix/"+p.name, func(t *testing.T) {
			f := command.NewFake(t)
			f.Expect(command.Expectation{Argv: argvFor(p.pre, "/sbin/zfs", "remap", "tank/a")})
			c := New(f, p.opts)
			if err := c.Remap(ctx, "tank/a"); err != nil {
				t.Errorf("Remap() error = %v", err)
			}
			got := c.command("/sbin/zpool", "list")
			if all := append([]string{got.Name}, got.Args...); !slices.Equal(all, argvFor(p.pre, "/sbin/zpool", "list")) {
				t.Errorf("command(zpool list) = %v", all)
			}
		})
	}
}

// mutationCases are every mutation method with its expected argv after the tool.
var mutationCases = []struct {
	name string
	call func(c *Client) error
	args []string
}{
	{"create volume", func(c *Client) error {
		return c.Create(context.Background(), "tank/v", CreateOptions{Parents: true, Size: 1073741824,
			Properties: map[string]string{"volblocksize": "16K", "refreservation": "0"}})
	}, []string{"create", "-p", "-o", "refreservation=0", "-o", "volblocksize=16K", "-V", "1073741824", "tank/v"}},
	{"create filesystem", func(c *Client) error {
		return c.Create(context.Background(), "tank/fs", CreateOptions{})
	}, []string{"create", "tank/fs"}},
	{"create sparse volume with blocksize", func(c *Client) error {
		return c.Create(context.Background(), "tank/v", CreateOptions{Sparse: true, Blocksize: "8K", Size: 4096})
	}, []string{"create", "-s", "-b", "8K", "-V", "4096", "tank/v"}},
	{"create unmounted", func(c *Client) error {
		return c.Create(context.Background(), "tank/fs", CreateOptions{Unmounted: true})
	}, []string{"create", "-u", "tank/fs"}},
	{"destroy recursive force", func(c *Client) error {
		return c.Destroy(context.Background(), "tank/a", DestroyOptions{Recursive: true, Force: true})
	}, []string{"destroy", "-r", "-f", "-p", "tank/a"}},
	{"destroy snapshot defer", func(c *Client) error {
		return c.Destroy(context.Background(), "tank/a@s", DestroyOptions{Recursive: true, Force: true, Defer: true})
	}, []string{"destroy", "-r", "-f", "-p", "-d", "tank/a@s"}},
	{"destroy dependents", func(c *Client) error {
		return c.Destroy(context.Background(), "tank/a", DestroyOptions{Dependents: true})
	}, []string{"destroy", "-R", "-p", "tank/a"}},
	{"snapshot", func(c *Client) error {
		return c.Snapshot(context.Background(), "tank/a@s1", SnapshotOptions{Properties: map[string]string{"democratic-csi:csi_snapshot_name": "s1"}})
	}, []string{"snapshot", "-o", "democratic-csi:csi_snapshot_name=s1", "tank/a@s1"}},
	{"snapshot recursive", func(c *Client) error {
		return c.Snapshot(context.Background(), "tank/a@s1", SnapshotOptions{Recursive: true})
	}, []string{"snapshot", "-r", "tank/a@s1"}},
	{"rollback", func(c *Client) error {
		return c.Rollback(context.Background(), "tank/a@s1", RollbackOptions{Recent: true, Dependents: true, Force: true})
	}, []string{"rollback", "-r", "-R", "-f", "tank/a@s1"}},
	{"clone", func(c *Client) error {
		return c.Clone(context.Background(), "tank/a@volume-source-for-volume-b", "tank/b",
			CloneOptions{Properties: map[string]string{"democratic-csi:managed_resource": "true"}})
	}, []string{"clone", "-o", "democratic-csi:managed_resource=true", "tank/a@volume-source-for-volume-b", "tank/b"}},
	{"clone parents", func(c *Client) error {
		return c.Clone(context.Background(), "tank/a@s", "tank/x/b", CloneOptions{Parents: true})
	}, []string{"clone", "-p", "tank/a@s", "tank/x/b"}},
	{"promote", func(c *Client) error { return c.Promote(context.Background(), "tank/a") },
		[]string{"promote", "tank/a"}},
	{"rename", func(c *Client) error {
		return c.Rename(context.Background(), "tank/a", "tank/b", RenameOptions{Parents: true, Force: true})
	}, []string{"rename", "-p", "-f", "tank/a", "tank/b"}},
	{"rename all flags", func(c *Client) error {
		return c.Rename(context.Background(), "tank/a", "tank/b", RenameOptions{Parents: true, Unmounted: true, Force: true, Recursive: true})
	}, []string{"rename", "-p", "-u", "-f", "-r", "tank/a", "tank/b"}},
	{"set verbatim and sorted", func(c *Client) error {
		return c.Set(context.Background(), "tank/a", map[string]string{
			"democratic-csi:csi_share_volume_context": `{"server":"h"}`, "atime": "off"})
	}, []string{"set", "atime=off", `democratic-csi:csi_share_volume_context={"server":"h"}`, "tank/a"}},
	{"inherit", func(c *Client) error {
		return c.Inherit(context.Background(), "tank/a", "democratic-csi:freenas_nfs_share_id", InheritOptions{})
	}, []string{"inherit", "democratic-csi:freenas_nfs_share_id", "tank/a"}},
	{"inherit flags", func(c *Client) error {
		return c.Inherit(context.Background(), "tank/a", "atime", InheritOptions{Recursive: true, Received: true})
	}, []string{"inherit", "-r", "-S", "atime", "tank/a"}},
	{"unmount", func(c *Client) error { return c.Unmount(context.Background(), "tank/a") },
		[]string{"unmount", "tank/a"}},
	{"upgrade all", func(c *Client) error {
		return c.Upgrade(context.Background(), "", UpgradeOptions{All: true})
	}, []string{"upgrade", "-a"}},
	{"upgrade dataset", func(c *Client) error {
		return c.Upgrade(context.Background(), "tank/a", UpgradeOptions{Recursive: true, Version: "5"})
	}, []string{"upgrade", "-r", "-V", "5", "tank/a"}},
	{"remap", func(c *Client) error { return c.Remap(context.Background(), "tank/a") },
		[]string{"remap", "tank/a"}},
}

func TestMutationArgv(t *testing.T) {
	for _, mc := range mutationCases {
		for _, p := range prefixes {
			t.Run("scenario: zfs "+mc.name+"/"+p.name, func(t *testing.T) {
				f := command.NewFake(t)
				f.Expect(command.Expectation{Argv: argvFor(p.pre, "/sbin/zfs", mc.args...)})
				if err := mc.call(New(f, p.opts)); err != nil {
					t.Errorf("%s error = %v, want nil", mc.name, err)
				}
				if c := f.Calls()[0].Cmd; c.Sudo || c.Timeout != DefaultTimeout {
					t.Errorf("%s Cmd{Sudo, Timeout} = {%v, %v}, want {false, %v}", mc.name, c.Sudo, c.Timeout, DefaultTimeout)
				}
			})
		}
	}
}

func TestSetEmptyRunsNothing(t *testing.T) {
	t.Run("scenario: zfs set and inherit/Empty set", func(t *testing.T) {
		f := command.NewFake(t)
		if err := New(f, Options{}).Set(context.Background(), "tank/a", map[string]string{}); err != nil {
			t.Errorf("Set(empty) error = %v", err)
		}
		if n := len(f.Calls()); n != 0 {
			t.Errorf("Set(empty) made %d calls, want 0", n)
		}
	})
}

func TestIdempotentTolerance(t *testing.T) {
	ctx := context.Background()
	exists := "cannot create 'tank/a': dataset already exists\n"
	tests := []struct {
		name     string
		call     func(c *Client) error
		argv     []string
		stderr   string
		tolerate bool
		kind     error
	}{
		{"create existing", func(c *Client) error { return c.Create(ctx, "tank/a", CreateOptions{}) },
			[]string{"create", "tank/a"}, exists, true, ErrExists},
		{"snapshot existing", func(c *Client) error { return c.Snapshot(ctx, "tank/a@s", SnapshotOptions{}) },
			[]string{"snapshot", "tank/a@s"}, exists, true, ErrExists},
		{"clone existing", func(c *Client) error { return c.Clone(ctx, "tank/a@s", "tank/b", CloneOptions{}) },
			[]string{"clone", "tank/a@s", "tank/b"}, exists, true, ErrExists},
		{"destroy missing snapshot", func(c *Client) error { return c.Destroy(ctx, "tank/a@s", DestroyOptions{}) },
			[]string{"destroy", "-p", "tank/a@s"}, "could not find any snapshots to destroy; check snapshot names.\n", true, ErrNotExist},
		{"destroy missing dataset", func(c *Client) error { return c.Destroy(ctx, "tank/a", DestroyOptions{}) },
			[]string{"destroy", "-p", "tank/a"}, "cannot open 'tank/a': dataset does not exist\n", true, ErrNotExist},
		{"unmount unmounted", func(c *Client) error { return c.Unmount(ctx, "tank/a") },
			[]string{"unmount", "tank/a"}, "cannot unmount 'tank/a': not currently mounted\n", true, ErrNotMounted},
		{"promote not tolerated", func(c *Client) error { return c.Promote(ctx, "tank/a") },
			[]string{"promote", "tank/a"}, exists, false, ErrExists},
	}
	for _, tc := range tests {
		for _, idem := range []bool{true, false} {
			t.Run(fmt.Sprintf("scenario: Idempotent tolerance/%s idempotent=%v", tc.name, idem), func(t *testing.T) {
				f := command.NewFake(t)
				f.Expect(command.Expectation{
					Argv:   append([]string{"/sbin/zfs"}, tc.argv...),
					Result: command.Result{Stderr: []byte(tc.stderr), ExitCode: 1},
				})
				err := tc.call(New(f, Options{Idempotent: idem}))
				if idem && tc.tolerate {
					if err != nil {
						t.Errorf("%s error = %v, want nil", tc.name, err)
					}
					return
				}
				if !errors.Is(err, tc.kind) {
					t.Errorf("%s error = %v, want errors.Is %v", tc.name, err, tc.kind)
				}
			})
		}
	}
}

func TestClientErrors(t *testing.T) {
	ctx := context.Background()
	t.Run("scenario: Error type/timeout", func(t *testing.T) {
		f := command.NewFake(t)
		f.Expect(command.Expectation{
			Argv: []string{"/sbin/zfs", "promote", "tank/a"},
			Err:  &command.ExitError{TimedOut: true, Err: command.ErrTimeout},
		})
		err := New(f, Options{}).Promote(ctx, "tank/a")
		var zerr *Error
		if !errors.As(err, &zerr) || zerr.Op != OpPromote {
			t.Fatalf("Promote() error = %v, want *Error with Op %q", err, OpPromote)
		}
		if err.Error() != "Process killed due to timeout." {
			t.Errorf("error text = %q, want timeout text", err.Error())
		}
		if !errors.Is(err, command.ErrTimeout) {
			t.Errorf("errors.Is(err, command.ErrTimeout) = false, want true")
		}
	})
	t.Run("scenario: Error type/start failure", func(t *testing.T) {
		f := command.NewFake(t)
		f.Expect(command.Expectation{
			Argv: []string{"/sbin/zfs", "remap", "tank/a"},
			Err:  fmt.Errorf("command: start /sbin/zfs: %w", exec.ErrNotFound),
		})
		err := New(f, Options{}).Remap(ctx, "tank/a")
		var zerr *Error
		if !errors.As(err, &zerr) || zerr.Kind != nil || zerr.Op != OpRemap {
			t.Fatalf("Remap() error = %#v, want *Error{Op remap, Kind nil}", err)
		}
		if !errors.Is(err, exec.ErrNotFound) {
			t.Errorf("errors.Is(err, exec.ErrNotFound) = false, want true")
		}
	})
	t.Run("scenario: Error type/exit text", func(t *testing.T) {
		f := command.NewFake(t)
		f.Expect(command.Expectation{
			Argv:   []string{"/sbin/zfs", "promote", "tank/a"},
			Result: command.Result{Stderr: []byte("cannot promote 'tank/a': not a cloned filesystem\n"), ExitCode: 1},
		})
		err := New(f, Options{}).Promote(ctx, "tank/a")
		want := "cannot promote 'tank/a': not a cloned filesystem (exit code 1)"
		if err == nil || err.Error() != want {
			t.Errorf("Promote() error = %v, want %q", err, want)
		}
	})
}
