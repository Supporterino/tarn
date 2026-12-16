package zfs

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/Supporterino/tarn/internal/command"
)

func TestList(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name    string
		dataset string
		props   []string
		o       ListOptions
		want    []string
	}{
		{"scenario: zfs list arguments/Snapshots of a dataset", "tank/a",
			[]string{"name", "democratic-csi:managed_resource"}, ListOptions{Types: []string{"snapshot"}},
			[]string{"list", "-Hp", "-t", "snapshot", "-o", "name,democratic-csi:managed_resource", "tank/a"}},
		{"scenario: zfs list arguments/Defaults and recursion", "tank", nil,
			ListOptions{Recursive: true, Depth: 2, SortDesc: []string{"creation"}},
			[]string{"list", "-r", "-d", "2", "-Hp", "-S", "creation", "-o", "name,used,avail,refer,type,mountpoint", "tank"}},
		{"types joined", "", []string{"name"}, ListOptions{Types: []string{"filesystem", "volume"}},
			[]string{"list", "-Hp", "-t", "filesystem,volume", "-o", "name"}},
		{"sort order", "", []string{"name"}, ListOptions{SortAsc: []string{"name"}, SortDesc: []string{"used"}},
			[]string{"list", "-Hp", "-s", "name", "-S", "used", "-o", "name"}},
		{"empty props use defaults", "", []string{}, ListOptions{},
			[]string{"list", "-Hp", "-o", "name,used,avail,refer,type,mountpoint"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := command.NewFake(t)
			f.Expect(command.Expectation{Argv: append([]string{"/sbin/zfs"}, tc.want...)})
			if _, err := New(f, Options{}).List(ctx, tc.dataset, tc.props, tc.o); err != nil {
				t.Fatalf("List() error = %v", err)
			}
		})
	}

	t.Run("scenario: zfs list parsing", func(t *testing.T) {
		f := command.NewFake(t)
		f.Expect(command.Expectation{
			Argv:   []string{"/sbin/zfs", "list", "-Hp", "-o", "name,used,avail,refer,type,mountpoint"},
			Result: command.Result{Stdout: []byte(readFixture(t, "zfs-list-Hp.txt"))},
		})
		res, err := New(f, Options{}).List(ctx, "", nil, ListOptions{})
		if err != nil {
			t.Fatalf("List() error = %v", err)
		}
		if len(res.Rows) != 3 {
			t.Fatalf("List() rows = %d, want 3", len(res.Rows))
		}
		for i, row := range res.Rows {
			if len(row) != 6 {
				t.Errorf("Rows[%d] has %d columns, want 6", i, len(row))
			}
		}
		if n, ok := res.Indexed[0]["used"].Int64(); !ok || n != 1073872896 {
			t.Errorf("Indexed[0][used].Int64() = %d, %v, want 1073872896, true", n, ok)
		}
		if res.Indexed[2]["mountpoint"].IsSet() {
			t.Errorf("volume mountpoint %q is set, want unset", res.Indexed[2]["mountpoint"])
		}
	})

	t.Run("scenario: zfs list parsing/JSON user property", func(t *testing.T) {
		const prop = "democratic-csi:csi_share_volume_context"
		const want = `{"node_attach_driver":"nfs","server":"h","share":"/mnt/tank/a"}`
		f := command.NewFake(t)
		f.Expect(command.Expectation{
			Argv:   []string{"/sbin/zfs", "list", "-Hp", "-o", "name," + prop},
			Result: command.Result{Stdout: []byte(readFixture(t, "zfs-list-Hp-context.txt"))},
		})
		res, err := New(f, Options{}).List(ctx, "", []string{"name", prop}, ListOptions{})
		if err != nil {
			t.Fatalf("List() error = %v", err)
		}
		if len(res.Indexed) != 1 || string(res.Indexed[0][prop]) != want {
			t.Errorf("List() indexed = %v, want one row with %q", res.Indexed, want)
		}
	})

	t.Run("error is wrapped", func(t *testing.T) {
		f := command.NewFake(t)
		f.Expect(command.Expectation{
			Argv:   []string{"/sbin/zfs", "list", "-Hp", "-o", "name", "tank/nope"},
			Result: command.Result{ExitCode: 1, Stderr: []byte("cannot open 'tank/nope': dataset does not exist")},
		})
		_, err := New(f, Options{}).List(ctx, "tank/nope", []string{"name"}, ListOptions{})
		var ze *Error
		if !errors.Is(err, ErrNotExist) || !errors.As(err, &ze) || ze.Op != OpList {
			t.Errorf("List() error = %v, want ErrNotExist from OpList", err)
		}
	})
}

func TestGet(t *testing.T) {
	ctx := context.Background()
	const cols = "name,property,value,received,source"
	tests := []struct {
		name  string
		props []string
		o     GetOptions
		want  []string
	}{
		{"scenario: zfs get arguments/Property list", []string{"volsize", "refquota"}, GetOptions{},
			[]string{"get", "-Hp", "-o", cols, "volsize,refquota", "tank/a"}},
		{"scenario: zfs get arguments/All by default", nil, GetOptions{},
			[]string{"get", "-Hp", "-o", cols, "all", "tank/a"}},
		{"recursive before -Hp", nil, GetOptions{Recursive: true},
			[]string{"get", "-r", "-Hp", "-o", cols, "all", "tank/a"}},
		{"types and sources", []string{"used"}, GetOptions{Types: []string{"a", "b"}, Sources: []string{"local", "default"}},
			[]string{"get", "-Hp", "-o", cols, "-t", "a,b", "-s", "local,default", "used", "tank/a"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := command.NewFake(t)
			f.Expect(command.Expectation{Argv: append([]string{"/sbin/zfs"}, tc.want...)})
			if _, err := New(f, Options{}).Get(ctx, "tank/a", tc.props, tc.o); err != nil {
				t.Fatalf("Get() error = %v", err)
			}
		})
	}

	t.Run("scenario: zfs get parsing", func(t *testing.T) {
		props := []string{"mountpoint", "origin", "refquota", "democratic-csi:csi_volume_name"}
		f := command.NewFake(t)
		f.Expect(command.Expectation{
			Argv:   []string{"/sbin/zfs", "get", "-Hp", "-o", cols, "mountpoint,origin,refquota,democratic-csi:csi_volume_name", "tank/a"},
			Result: command.Result{Stdout: []byte(readFixture(t, "zfs-get-Hp.txt"))},
		})
		got, err := New(f, Options{}).Get(ctx, "tank/a", props, GetOptions{})
		if err != nil {
			t.Fatalf("Get() error = %v", err)
		}
		a := got["tank/a"]
		if a["origin"].Value.IsSet() {
			t.Errorf("origin %q is set, want unset", a["origin"].Value)
		}
		if n, ok := a["refquota"].Value.Int64(); !ok || n != 0 {
			t.Errorf("refquota.Int64() = %d, %v, want 0, true", n, ok)
		}
		wantSrc := map[string]string{"mountpoint": "default", "origin": "-", "refquota": "default",
			"democratic-csi:csi_volume_name": "inherited from tank"}
		for p, s := range wantSrc {
			if a[p].Source != s {
				t.Errorf("%s source = %q, want %q", p, a[p].Source, s)
			}
		}
	})

	t.Run("error is wrapped", func(t *testing.T) {
		f := command.NewFake(t)
		f.Expect(command.Expectation{
			Argv:   []string{"/sbin/zfs", "get", "-Hp", "-o", cols, "all", "tank/nope"},
			Result: command.Result{ExitCode: 1, Stderr: []byte("cannot open 'tank/nope': dataset does not exist")},
		})
		_, err := New(f, Options{}).Get(ctx, "tank/nope", nil, GetOptions{})
		var ze *Error
		if !errors.Is(err, ErrNotExist) || !errors.As(err, &ze) || ze.Op != OpGet {
			t.Errorf("Get() error = %v, want ErrNotExist from OpGet", err)
		}
	})
}

func TestQueryPrefixes(t *testing.T) {
	for _, p := range prefixes {
		t.Run(p.name, func(t *testing.T) {
			f := command.NewFake(t)
			want := argvFor(p.pre, "/sbin/zfs", "list", "-Hp", "-o", "name")
			f.Expect(command.Expectation{Argv: want})
			if _, err := New(f, p.opts).List(context.Background(), "", []string{"name"}, ListOptions{}); err != nil {
				t.Fatalf("List() error = %v", err)
			}
			c := f.Calls()[0].Cmd
			if got := append([]string{c.Name}, c.Args...); !slices.Equal(got, want) {
				t.Errorf("List() argv = %v, want %v", got, want)
			}
		})
	}
}
