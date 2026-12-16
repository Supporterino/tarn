package zfs

import (
	"context"
	"errors"
	"testing"

	"github.com/Supporterino/tarn/internal/command"
)

func TestZpoolList(t *testing.T) {
	ctx := context.Background()
	t.Run("scenario: zpool list", func(t *testing.T) {
		f := command.NewFake(t)
		f.Expect(command.Expectation{
			Argv:   []string{"/sbin/zpool", "list", "-Hp", "-o", "name,size,allocated,free,cap,health,altroot", "tank"},
			Result: command.Result{Stdout: []byte(readFixture(t, "zpool-list-Hp.txt"))},
		})
		res, err := New(f, Options{}).ZpoolList(ctx, []string{"tank"}, nil)
		if err != nil {
			t.Fatalf("ZpoolList() error = %v", err)
		}
		if n, ok := res.Indexed[0]["free"].Int64(); !ok || n != 9663676416 {
			t.Errorf("free.Int64() = %d, %v, want 9663676416, true", n, ok)
		}
	})
	for _, p := range prefixes {
		t.Run("scenario: Chroot and sudo prefix/"+p.name, func(t *testing.T) {
			f := command.NewFake(t)
			f.Expect(command.Expectation{Argv: argvFor(p.pre, "/sbin/zpool", "list", "-Hp", "-o", "name,size,allocated,free,cap,health,altroot")})
			if _, err := New(f, p.opts).ZpoolList(ctx, nil, nil); err != nil {
				t.Fatalf("ZpoolList() error = %v", err)
			}
		})
	}
	t.Run("error is wrapped", func(t *testing.T) {
		f := command.NewFake(t)
		f.Expect(command.Expectation{
			Argv:   []string{"/sbin/zpool", "list", "-Hp", "-o", "name", "x"},
			Result: command.Result{ExitCode: 1, Stderr: []byte("cannot open 'x': no such pool")},
		})
		_, err := New(f, Options{}).ZpoolList(ctx, []string{"x"}, []string{"name"})
		var ze *Error
		if !errors.As(err, &ze) || ze.Op != OpZpoolList {
			t.Errorf("ZpoolList() error = %v, want *Error with OpZpoolList", err)
		}
	})
}

func TestZpoolGet(t *testing.T) {
	ctx := context.Background()
	t.Run("scenario: zpool get", func(t *testing.T) {
		f := command.NewFake(t)
		f.Expect(command.Expectation{
			Argv:   []string{"/sbin/zpool", "get", "-Hp", "-o", "name,property,value,source", "size,free", "tank"},
			Result: command.Result{Stdout: []byte("tank\tsize\t1000\t-\ntank\tfree\t600\t-\n")},
		})
		res, err := New(f, Options{}).ZpoolGet(ctx, []string{"tank"}, []string{"size", "free"})
		if err != nil {
			t.Fatalf("ZpoolGet() error = %v", err)
		}
		p := res["tank"]["free"]
		if n, ok := p.Value.Int64(); !ok || n != 600 {
			t.Errorf("free.Value.Int64() = %d, %v, want 600, true", n, ok)
		}
		if p.Received.IsSet() || p.Source != "-" {
			t.Errorf("free = %+v, want Received unset and Source -", p)
		}
	})
	t.Run("all by default, short lines skipped", func(t *testing.T) {
		f := command.NewFake(t)
		f.Expect(command.Expectation{
			Argv:   []string{"/sbin/zpool", "get", "-Hp", "-o", "name,property,value,source", "all"},
			Result: command.Result{Stdout: []byte("junk\n\ntank\tsize\n")},
		})
		res, err := New(f, Options{}).ZpoolGet(ctx, nil, nil)
		if err != nil {
			t.Fatalf("ZpoolGet() error = %v", err)
		}
		if len(res) != 1 || res["tank"]["size"].Value != "" {
			t.Errorf("ZpoolGet() = %v, want only tank/size with empty value", res)
		}
	})
}

func TestZpoolStatus(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name string
		res  command.Result
		want string
	}{
		{"scenario: zpool status/Online pool", command.Result{Stdout: []byte(readFixture(t, "zpool-status.txt"))}, "ONLINE"},
		{"scenario: zpool status/Failure", command.Result{ExitCode: 1, Stderr: []byte("cannot open 'tank': no such pool")}, "UNKNOWN"},
		{"scenario: zpool status/No state line", command.Result{Stdout: []byte("  pool: tank\n")}, "UNKNOWN"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := command.NewFake(t)
			f.Expect(command.Expectation{Argv: []string{"/sbin/zpool", "status", "tank"}, Result: tc.res})
			got, err := New(f, Options{}).ZpoolStatus(ctx, "tank")
			if err != nil || got != tc.want {
				t.Errorf("ZpoolStatus(tank) = %q, %v, want %q, nil", got, err, tc.want)
			}
		})
	}
	t.Run("no pool argument", func(t *testing.T) {
		f := command.NewFake(t)
		f.Expect(command.Expectation{Argv: []string{"/sbin/zpool", "status"}, Result: command.Result{Stdout: []byte(" state: DEGRADED\n")}})
		if got, err := New(f, Options{}).ZpoolStatus(ctx, ""); err != nil || got != "DEGRADED" {
			t.Errorf("ZpoolStatus() = %q, %v, want DEGRADED, nil", got, err)
		}
	})
}

func TestZpoolUnported(t *testing.T) {
	ctx := context.Background()
	f := command.NewFake(t)
	c := New(f, Options{})
	stubs := map[string]func(context.Context, string, ...string) error{
		"add": c.ZpoolAdd, "attach": c.ZpoolAttach, "checkpoint": c.ZpoolCheckpoint, "clear": c.ZpoolClear,
		"create": c.ZpoolCreate, "destroy": c.ZpoolDestroy, "detach": c.ZpoolDetach, "export": c.ZpoolExport,
		"history": c.ZpoolHistory, "import": c.ZpoolImport, "iostat": c.ZpoolIostat, "labelclear": c.ZpoolLabelclear,
		"offline": c.ZpoolOffline, "online": c.ZpoolOnline, "reguid": c.ZpoolReguid, "remove": c.ZpoolRemove,
		"reopen": c.ZpoolReopen, "replace": c.ZpoolReplace, "scrub": c.ZpoolScrub, "set": c.ZpoolSet,
		"split": c.ZpoolSplit, "upgrade": c.ZpoolUpgrade,
	}
	if len(stubs) != 22 {
		t.Fatalf("stub table has %d entries, want 22", len(stubs))
	}
	for name, fn := range stubs {
		t.Run("scenario: Unported zpool subcommands/"+name, func(t *testing.T) {
			if err := fn(ctx, "tank"); !errors.Is(err, errors.ErrUnsupported) {
				t.Errorf("Zpool %s error = %v, want ErrUnsupported", name, err)
			}
		})
	}
	if calls := f.Calls(); len(calls) != 0 {
		t.Errorf("stubs ran %d commands, want 0", len(calls))
	}
}
