package zfstest

import (
	"context"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/Supporterino/tarn/internal/clients/zfs"
)

// prop returns one property of one dataset through the public API.
func prop(ctx context.Context, t *testing.T, api zfs.API, name, p string) zfs.Property {
	t.Helper()
	got, err := api.Get(ctx, name, []string{p}, zfs.GetOptions{})
	if err != nil {
		t.Fatalf("Get(%q, %q) error = %v", name, p, err)
	}
	return got[name][canonProp(p)]
}

func TestGetErrorsAndShape(t *testing.T) {
	ctx := context.Background()
	z := newTank(Options{}, gib)
	var api zfs.API = z
	t.Run("scenario: Errors look like real ZFS, Missing dataset", func(t *testing.T) {
		_, err := api.Get(ctx, "tank/nope", nil, zfs.GetOptions{})
		checkFailure(t, err, zfs.OpGet, zfs.ErrNotExist, "cannot open 'tank/nope': dataset does not exist (exit code 1)")
	})
	t.Run("missing dataset on Set and Inherit", func(t *testing.T) {
		checkFailure(t, api.Set(ctx, "tank/nope", map[string]string{"a:b": "c"}), zfs.OpSet, zfs.ErrNotExist, "dataset does not exist")
		checkFailure(t, api.Inherit(ctx, "tank/nope", "a:b", zfs.InheritOptions{}), zfs.OpInherit, zfs.ErrNotExist, "dataset does not exist")
	})
	t.Run("Set with no properties is a no-op", func(t *testing.T) {
		if err := api.Set(ctx, "tank", nil); err != nil {
			t.Errorf("Set(nil) = %v, want nil", err)
		}
	})
	t.Run("received is unset", func(t *testing.T) {
		if got := prop(ctx, t, api, "tank", "type"); got.Received != "-" {
			t.Errorf("Received = %q, want -", got.Received)
		}
	})
	t.Run("canceled context", func(t *testing.T) {
		c, cancel := context.WithCancel(ctx)
		cancel()
		if _, err := api.Get(c, "tank", nil, zfs.GetOptions{}); err == nil {
			t.Error("Get(canceled) = nil, want an error")
		}
		if err := api.Set(c, "tank", map[string]string{"a:b": "c"}); err == nil {
			t.Error("Set(canceled) = nil, want an error")
		}
	})
}

func TestPropertiesInheritance(t *testing.T) {
	ctx := context.Background()
	const managed = "democratic-csi:managed_resource"
	z := newTank(Options{}, 10*gib)
	var api zfs.API = z
	mustOK(t,
		api.Create(ctx, "tank/a", zfs.CreateOptions{}),
		api.Create(ctx, "tank/a/b", zfs.CreateOptions{}),
		api.Set(ctx, "tank", map[string]string{managed: "true", "refquota": "1048576"}),
		api.Snapshot(ctx, "tank/a/b@s", zfs.SnapshotOptions{}),
	)

	t.Run("scenario: Inherited user property", func(t *testing.T) {
		want := zfs.Property{Value: "true", Received: "-", Source: "inherited from tank"}
		if got := prop(ctx, t, api, "tank/a", managed); got != want {
			t.Errorf("Get(tank/a, %s) = %+v, want %+v", managed, got, want)
		}
		want.Source = "inherited from tank"
		if got := prop(ctx, t, api, "tank/a/b", managed); got != want {
			t.Errorf("Get(tank/a/b) = %+v, want %+v", got, want)
		}
	})
	t.Run("snapshots inherit from their dataset chain", func(t *testing.T) {
		if got := prop(ctx, t, api, "tank/a/b@s", managed); got.Value != "true" || got.Source != "inherited from tank" {
			t.Errorf("Get(tank/a/b@s) = %+v, want true inherited from tank", got)
		}
	})
	t.Run("local value", func(t *testing.T) {
		if got := prop(ctx, t, api, "tank", managed); got.Value != "true" || got.Source != "local" {
			t.Errorf("Get(tank) = %+v, want true local", got)
		}
		mustOK(t, api.Set(ctx, "tank/a", map[string]string{managed: "false"}))
		if got := prop(ctx, t, api, "tank/a/b", managed); got.Value != "false" || got.Source != "inherited from tank/a" {
			t.Errorf("Get(tank/a/b) = %+v, want false inherited from tank/a", got)
		}
	})
	t.Run("scenario: Unset user property", func(t *testing.T) {
		got := prop(ctx, t, api, "tank/a", "democratic-csi:csi_volume_name")
		if got.Value.IsSet() || got.Value != "-" || got.Source != "-" {
			t.Errorf("Get(unset) = %+v, want value - source -", got)
		}
	})
	t.Run("scenario: Inherit removes the local value", func(t *testing.T) {
		mustOK(t, api.Inherit(ctx, "tank/a", managed, zfs.InheritOptions{}))
		if got := prop(ctx, t, api, "tank/a", managed); got.Value != "true" || got.Source != "inherited from tank" {
			t.Errorf("Get(tank/a) after Inherit = %+v, want true inherited from tank", got)
		}
	})
	t.Run("Inherit recursive", func(t *testing.T) {
		mustOK(t,
			api.Set(ctx, "tank/a", map[string]string{"x:y": "1"}),
			api.Set(ctx, "tank/a/b", map[string]string{"x:y": "2"}),
			api.Set(ctx, "tank/a/b@s", map[string]string{"x:y": "3"}),
			api.Inherit(ctx, "tank/a", "x:y", zfs.InheritOptions{Recursive: true, Received: true}),
		)
		for _, n := range []string{"tank/a", "tank/a/b", "tank/a/b@s"} {
			if got := prop(ctx, t, api, n, "x:y"); got.Value != "-" {
				t.Errorf("Get(%s, x:y) = %+v, want unset", n, got)
			}
		}
	})
	t.Run("scenario: non-inheritable refquota", func(t *testing.T) {
		if got := prop(ctx, t, api, "tank", "refquota"); got.Value != "1048576" || got.Source != "local" {
			t.Errorf("Get(tank, refquota) = %+v, want 1048576 local", got)
		}
		if got := prop(ctx, t, api, "tank/a", "refquota"); got.Value != "0" || got.Source != "default" {
			t.Errorf("Get(tank/a, refquota) = %+v, want 0 default", got)
		}
	})
	t.Run("scenario: mountpoint default", func(t *testing.T) {
		if got := prop(ctx, t, api, "tank/a", "mountpoint"); got.Value != "/tank/a" || got.Source != "default" {
			t.Errorf("Get(tank/a, mountpoint) = %+v, want /tank/a default", got)
		}
		if got := prop(ctx, t, api, "tank/a/b@s", "mountpoint"); got.Value != "-" || got.Source != "-" {
			t.Errorf("Get(snapshot, mountpoint) = %+v, want -", got)
		}
	})
	t.Run("mountpoint inherits with the path appended", func(t *testing.T) {
		mustOK(t, api.Set(ctx, "tank/a", map[string]string{"mountpoint": "/mnt/a"}))
		if got := prop(ctx, t, api, "tank/a/b", "mountpoint"); got.Value != "/mnt/a/b" || got.Source != "inherited from tank/a" {
			t.Errorf("Get(tank/a/b, mountpoint) = %+v, want /mnt/a/b inherited from tank/a", got)
		}
	})
}

func TestGetComputedProperties(t *testing.T) {
	ctx := context.Background()
	at := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	z := newTank(Options{Now: func() time.Time { return at }}, 10*gib)
	var api zfs.API = z
	mustOK(t,
		api.Create(ctx, "tank/v", zfs.CreateOptions{Size: gib}),
		api.Create(ctx, "tank/t", zfs.CreateOptions{Size: gib, Sparse: true}),
		api.Create(ctx, "tank/a", zfs.CreateOptions{}),
		api.Snapshot(ctx, "tank/v@s", zfs.SnapshotOptions{}),
		api.Snapshot(ctx, "tank/a@s", zfs.SnapshotOptions{}),
		api.Clone(ctx, "tank/a@s", "tank/b", zfs.CloneOptions{}),
		api.Clone(ctx, "tank/a@s", "tank/c", zfs.CloneOptions{}),
		z.SetReferenced("tank/a", 4096),
	)
	for _, c := range []struct {
		name, prop, val, src string
	}{
		{"tank/a", "name", "tank/a", "-"},
		{"tank/a", "type", "filesystem", "-"},
		{"tank/v", "type", "volume", "-"},
		{"tank/v@s", "type", "snapshot", "-"},
		{"tank/a", "creation", strconv.FormatInt(at.Unix(), 10), "-"},
		{"tank/a", "referenced", "4096", "-"},
		{"tank/a", "refer", "4096", "-"},
		{"tank/a", "used", "4096", "-"},
		{"tank/a@s", "used", "0", "-"},
		{"tank/a@s", "available", "-", "-"},
		{"tank/a", "origin", "-", "-"},
		{"tank/a", "clones", "-", "-"},
		{"tank/b", "origin", "tank/a@s", "-"},
		{"tank/a@s", "clones", "tank/b,tank/c", "-"},
		{"tank/v", "volsize", "1073741824", "local"},
		{"tank/v@s", "volsize", "1073741824", "-"},
		{"tank/a", "volsize", "-", "-"},
		{"tank/v", "refreservation", "1073741824", "local"},
		{"tank/t", "refreservation", "0", "default"},
		{"tank/v", "mountpoint", "-", "-"},
		{"tank/a", "reservation", "0", "default"},
		{"tank/a", "quota", "0", "default"},
		{"tank/v", "volblocksize", "-", "-"},
	} {
		got := prop(ctx, t, api, c.name, c.prop)
		if got.Value != zfs.Value(c.val) || got.Source != c.src {
			t.Errorf("Get(%s, %s) = %q source %q, want %q source %q", c.name, c.prop, got.Value, got.Source, c.val, c.src)
		}
	}
	t.Run("scenario: Clones and origin", func(t *testing.T) {
		if got := prop(ctx, t, api, "tank/b", "origin").Value; got != "tank/a@s" {
			t.Errorf("origin of tank/b = %q, want tank/a@s", got)
		}
	})
	t.Run("scenario: Space accounting, Thick and thin volumes", func(t *testing.T) {
		zz := newTank(Options{}, 10*gib)
		var a zfs.API = zz
		mustOK(t,
			a.Create(ctx, "tank/v1", zfs.CreateOptions{Size: gib}),
			a.Create(ctx, "tank/v2", zfs.CreateOptions{Size: gib, Properties: map[string]string{"refreservation": "0"}}),
		)
		if got := prop(ctx, t, a, "tank", "used").Value; got != "1073741824" {
			t.Errorf("used(tank) = %q, want 1073741824", got)
		}
		if got := prop(ctx, t, a, "tank", "available").Value; got != "9663676416" {
			t.Errorf("available(tank) = %q, want 9663676416", got)
		}
		if got := prop(ctx, t, a, "tank", "avail"); got.Value != "9663676416" {
			t.Errorf("avail(tank) = %+v, want the available value", got)
		}
	})
	t.Run("scenario: Space accounting, Refquota caps available", func(t *testing.T) {
		zz := newTank(Options{}, 10*gib)
		var a zfs.API = zz
		mustOK(t, a.Create(ctx, "tank/fs", zfs.CreateOptions{Properties: map[string]string{"refquota": "1048576"}}), zz.SetReferenced("tank/fs", 1024))
		if got := prop(ctx, t, a, "tank/fs", "available").Value; got != "1047552" {
			t.Errorf("available(tank/fs) = %q, want 1047552", got)
		}
	})
}

func TestSetVolsizeAndSpace(t *testing.T) {
	ctx := context.Background()
	z := newTank(Options{}, 10*gib)
	var api zfs.API = z
	mustOK(t, api.Create(ctx, "tank/v", zfs.CreateOptions{Size: gib}), api.Create(ctx, "tank/fs", zfs.CreateOptions{}))
	mustOK(t, api.Set(ctx, "tank/v", map[string]string{"volsize": "2147483648"}))
	if got := prop(ctx, t, api, "tank/v", "volsize").Value; got != "2147483648" {
		t.Errorf("volsize = %q, want 2147483648", got)
	}
	if got := prop(ctx, t, api, "tank", "used").Value; got != "2147483648" {
		t.Errorf("used(tank) after volsize grow = %q, want 2147483648 (thick refreservation follows)", got)
	}
	mustOK(t, api.Set(ctx, "tank/v", map[string]string{"refreservation": "1M"}))
	if got := prop(ctx, t, api, "tank", "used").Value; got != "1048576" {
		t.Errorf("used(tank) with refreservation=1M = %q, want 1048576", got)
	}
	checkFailure(t, api.Set(ctx, "tank/fs", map[string]string{"volsize": "1G"}), zfs.OpSet, nil, "'volsize' does not apply")
	checkFailure(t, api.Set(ctx, "tank/v", map[string]string{"volsize": "x"}), zfs.OpSet, nil, "positive size")
	mustOK(t, api.Set(ctx, "tank/fs", map[string]string{"quota": "1M"}))
	if got := prop(ctx, t, api, "tank/fs", "quota"); got.Value != "1M" || got.Source != "local" {
		t.Errorf("quota = %+v, want 1M local", got)
	}
}

func TestGetAllRecursiveFilters(t *testing.T) {
	ctx := context.Background()
	z := newTank(Options{}, 10*gib)
	var api zfs.API = z
	mustOK(t,
		api.Create(ctx, "tank/a", zfs.CreateOptions{Properties: map[string]string{"x:local": "1"}}),
		api.Create(ctx, "tank/a/v", zfs.CreateOptions{Size: mib}),
		api.Set(ctx, "tank", map[string]string{"x:root": "r"}),
		api.Snapshot(ctx, "tank/a@s", zfs.SnapshotOptions{}),
	)
	t.Run("all is deterministic and includes user properties of the chain", func(t *testing.T) {
		got, err := api.Get(ctx, "tank/a", nil, zfs.GetOptions{})
		if err != nil {
			t.Fatal(err)
		}
		props := got["tank/a"]
		for _, want := range []string{"name", "type", "available", "mountpoint", "x:local", "x:root"} {
			if _, ok := props[want]; !ok {
				t.Errorf("Get(all) lacks %q", want)
			}
		}
		again, _ := api.Get(ctx, "tank/a", []string{"all"}, zfs.GetOptions{})
		if diff := cmp.Diff(got, again); diff != "" {
			t.Errorf("Get(nil) and Get(all) differ (-nil +all):\n%s", diff)
		}
	})
	t.Run("recursive includes descendants and snapshots", func(t *testing.T) {
		got, err := api.Get(ctx, "tank/a", []string{"type"}, zfs.GetOptions{Recursive: true})
		if err != nil {
			t.Fatal(err)
		}
		want := map[string]map[string]zfs.Property{
			"tank/a":   {"type": {Value: "filesystem", Received: "-", Source: "-"}},
			"tank/a@s": {"type": {Value: "snapshot", Received: "-", Source: "-"}},
			"tank/a/v": {"type": {Value: "volume", Received: "-", Source: "-"}},
		}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("Get(recursive) (-want +got):\n%s", diff)
		}
	})
	t.Run("types filter", func(t *testing.T) {
		got, err := api.Get(ctx, "tank/a", []string{"name"}, zfs.GetOptions{Recursive: true, Types: []string{"volume", "snapshot"}})
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := got["tank/a"]; ok || len(got) != 2 {
			t.Errorf("Get(types volume,snapshot) = %v, want only tank/a/v and tank/a@s", got)
		}
	})
	t.Run("sources filter", func(t *testing.T) {
		for _, c := range []struct {
			src  []string
			want []string
		}{
			{[]string{"local"}, []string{"x:local"}},
			{[]string{"inherited"}, []string{"x:root"}},
			{[]string{"default"}, []string{"mountpoint", "quota", "refquota", "refreservation", "reservation"}},
			{[]string{"none"}, []string{"available", "clones", "creation", "name", "origin", "referenced", "type", "used", "volsize"}},
		} {
			got, err := api.Get(ctx, "tank/a", nil, zfs.GetOptions{Sources: c.src})
			if err != nil {
				t.Fatal(err)
			}
			var names []string
			for p := range got["tank/a"] {
				names = append(names, p)
			}
			slices.Sort(names)
			if diff := cmp.Diff(c.want, names); diff != "" {
				t.Errorf("Get(Sources %v) (-want +got):\n%s", c.src, diff)
			}
		}
	})
}

func TestGetInjectedFailure(t *testing.T) {
	// scenario: zpool views and fault injection, Injected failure
	ctx := context.Background()
	z := newTank(Options{}, gib)
	var api zfs.API = z
	mustOK(t, api.Create(ctx, "tank/a", zfs.CreateOptions{}))
	z.FailNext(zfs.OpGet, "tank/a", "cannot open 'tank/a': dataset is busy")
	_, err := api.Get(ctx, "tank/a", nil, zfs.GetOptions{})
	checkFailure(t, err, zfs.OpGet, zfs.ErrBusy, "dataset is busy")
	if _, err := api.Get(ctx, "tank/a", nil, zfs.GetOptions{}); err != nil {
		t.Errorf("second Get() = %v, want nil", err)
	}
}

func TestSharedInterface(t *testing.T) {
	// scenario: Shared interface
	var _ zfs.API = (*ZFS)(nil)
}
