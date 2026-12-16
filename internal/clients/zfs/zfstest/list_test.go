package zfstest

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/Supporterino/tarn/internal/clients/zfs"
)

// names lists the first column of a List result.
func names(ctx context.Context, t *testing.T, api zfs.API, dataset string, o zfs.ListOptions) [][]string {
	t.Helper()
	res, err := api.List(ctx, dataset, []string{"name"}, o)
	if err != nil {
		t.Fatalf("List(%q, %+v) error = %v", dataset, o, err)
	}
	return res.Rows
}

func rows(names ...string) [][]string {
	out := make([][]string, len(names))
	for i, n := range names {
		out[i] = []string{n}
	}
	return out
}

func TestListRootDataset(t *testing.T) {
	// scenario: In-memory ZFS construction, Root dataset exists
	var api zfs.API = New(Options{}, Pool{Name: "tank", Size: 10 * gib})
	res, err := api.List(context.Background(), "tank", []string{"name", "type"}, zfs.ListOptions{})
	if err != nil {
		t.Fatal(err)
	}
	want := zfs.ListResult{
		Properties: []string{"name", "type"},
		Rows:       [][]string{{"tank", "filesystem"}},
		Indexed:    []map[string]zfs.Value{{"name": "tank", "type": "filesystem"}},
	}
	if diff := cmp.Diff(want, res); diff != "" {
		t.Errorf("List(tank) (-want +got):\n%s", diff)
	}
}

func TestListDefaultProperties(t *testing.T) {
	ctx := context.Background()
	var api zfs.API = newTank(Options{}, 10*gib)
	mustOK(t, api.Create(ctx, "tank/a", zfs.CreateOptions{}))
	res, err := api.List(ctx, "tank/a", nil, zfs.ListOptions{})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"tank/a", "0", "10737418240", "0", "filesystem", "/tank/a"}
	if diff := cmp.Diff(zfs.DefaultZFSListProperties(), res.Properties); diff != "" {
		t.Errorf("Properties (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff([][]string{want}, res.Rows); diff != "" {
		t.Errorf("Rows (-want +got):\n%s", diff)
	}
	if got := res.Indexed[0]["avail"]; got != "10737418240" {
		t.Errorf("Indexed[0][avail] = %q, want 10737418240", got)
	}
}

func TestListSelection(t *testing.T) {
	ctx := context.Background()
	z := newTank(Options{}, 10*gib)
	var api zfs.API = z
	mustOK(t,
		api.Create(ctx, "tank/b", zfs.CreateOptions{}),
		api.Create(ctx, "tank/a", zfs.CreateOptions{}),
		api.Create(ctx, "tank/a/x", zfs.CreateOptions{}),
		api.Create(ctx, "tank/a/x/y", zfs.CreateOptions{}),
		api.Create(ctx, "tank/a-b", zfs.CreateOptions{}),
		api.Create(ctx, "tank/v", zfs.CreateOptions{Size: mib}),
		api.Snapshot(ctx, "tank/a@s2", zfs.SnapshotOptions{}),
		api.Snapshot(ctx, "tank/a@s1", zfs.SnapshotOptions{}),
		api.Snapshot(ctx, "tank/a/x@s3", zfs.SnapshotOptions{}),
	)
	for _, c := range []struct {
		name string
		ds   string
		o    zfs.ListOptions
		want [][]string
	}{
		{"scenario: List selection and order, only the named dataset", "tank/a", zfs.ListOptions{}, rows("tank/a")},
		{"default order is component-wise", "tank", zfs.ListOptions{Recursive: true},
			rows("tank", "tank/a", "tank/a/x", "tank/a/x/y", "tank/a-b", "tank/b", "tank/v")},
		{"empty name lists every pool tree", "", zfs.ListOptions{}, rows("tank", "tank/a", "tank/a/x", "tank/a/x/y", "tank/a-b", "tank/b", "tank/v")},
		{"scenario: Depth 1", "tank", zfs.ListOptions{Depth: 1}, rows("tank", "tank/a", "tank/a-b", "tank/b", "tank/v")},
		{"Depth 2", "tank/a", zfs.ListOptions{Depth: 2}, rows("tank/a", "tank/a/x", "tank/a/x/y")},
		{"Depth wins over Recursive", "tank", zfs.ListOptions{Recursive: true, Depth: 1}, rows("tank", "tank/a", "tank/a-b", "tank/b", "tank/v")},
		{"Depth bounds snapshots", "tank/a", zfs.ListOptions{Depth: 1, Types: []string{"snapshot"}}, rows("tank/a@s2", "tank/a@s1")},
		{"types volume", "tank", zfs.ListOptions{Recursive: true, Types: []string{"volume"}}, rows("tank/v")},
		{"types filesystem", "tank/a", zfs.ListOptions{Depth: 1, Types: []string{"filesystem"}}, rows("tank/a", "tank/a/x")},
		{"scenario: Types all, snapshots follow their dataset in creation order", "tank/a", zfs.ListOptions{Recursive: true, Types: []string{"all"}},
			rows("tank/a", "tank/a@s2", "tank/a@s1", "tank/a/x", "tank/a/x@s3", "tank/a/x/y")},
		{"snapshots of the named dataset only", "tank/a", zfs.ListOptions{Types: []string{"snapshot"}}, rows("tank/a@s2", "tank/a@s1")},
		{"comma-joined types", "tank/a", zfs.ListOptions{Types: []string{"filesystem,snapshot"}}, rows("tank/a", "tank/a@s2", "tank/a@s1")},
		{"a snapshot name lists that snapshot", "tank/a@s1", zfs.ListOptions{}, rows("tank/a@s1")},
	} {
		t.Run(c.name, func(t *testing.T) {
			if diff := cmp.Diff(c.want, names(ctx, t, api, c.ds, c.o)); diff != "" {
				t.Errorf("List(%q, %+v) (-want +got):\n%s", c.ds, c.o, diff)
			}
		})
	}
	t.Run("scenario: List selection and order, Missing dataset", func(t *testing.T) {
		_, err := api.List(ctx, "tank/nope", nil, zfs.ListOptions{})
		checkFailure(t, err, zfs.OpList, zfs.ErrNotExist, "cannot open 'tank/nope': dataset does not exist")
	})
	t.Run("empty result has no rows", func(t *testing.T) {
		res, err := api.List(ctx, "tank/b", []string{"name"}, zfs.ListOptions{Types: []string{"snapshot"}})
		if err != nil || len(res.Rows) != 0 || len(res.Indexed) != 0 {
			t.Errorf("List(no snapshots) = %+v, %v, want no rows", res, err)
		}
	})
	t.Run("scenario: Snapshot is listed", func(t *testing.T) {
		zz := newTank(Options{}, gib)
		var a zfs.API = zz
		mustOK(t, a.Create(ctx, "tank/a", zfs.CreateOptions{}), a.Snapshot(ctx, "tank/a@s1", zfs.SnapshotOptions{}))
		if diff := cmp.Diff(rows("tank/a@s1"), names(ctx, t, a, "tank/a", zfs.ListOptions{Types: []string{"snapshot"}})); diff != "" {
			t.Errorf("List(snapshots) (-want +got):\n%s", diff)
		}
	})
}

func TestListSort(t *testing.T) {
	ctx := context.Background()
	var tick atomic.Int64
	now := func() time.Time { return time.Unix(1_800_000_000+tick.Add(1), 0) }
	z := newTank(Options{Now: now}, 10*gib)
	var api zfs.API = z
	mustOK(t,
		api.Create(ctx, "tank/a", zfs.CreateOptions{}),
		api.Create(ctx, "tank/b", zfs.CreateOptions{}),
		api.Snapshot(ctx, "tank/a@s1", zfs.SnapshotOptions{}),
		api.Snapshot(ctx, "tank/b@s2", zfs.SnapshotOptions{}),
	)
	t.Run("scenario: Recursive snapshots sorted by creation", func(t *testing.T) {
		got := names(ctx, t, api, "tank", zfs.ListOptions{Recursive: true, Types: []string{"snapshot"}, SortDesc: []string{"creation"}})
		if diff := cmp.Diff(rows("tank/b@s2", "tank/a@s1"), got); diff != "" {
			t.Errorf("List(SortDesc creation) (-want +got):\n%s", diff)
		}
		got = names(ctx, t, api, "tank", zfs.ListOptions{Recursive: true, Types: []string{"snapshot"}, SortAsc: []string{"creation"}})
		if diff := cmp.Diff(rows("tank/a@s1", "tank/b@s2"), got); diff != "" {
			t.Errorf("List(SortAsc creation) (-want +got):\n%s", diff)
		}
	})

	z2 := newTank(Options{}, 10*gib)
	var api2 zfs.API = z2
	mustOK(t,
		api2.Create(ctx, "tank/big", zfs.CreateOptions{}),
		api2.Create(ctx, "tank/small", zfs.CreateOptions{}),
		api2.Create(ctx, "tank/mid", zfs.CreateOptions{}),
		api2.Create(ctx, "tank/mid2", zfs.CreateOptions{}),
		z2.SetReferenced("tank/big", 1000),
		z2.SetReferenced("tank/small", 9),
		z2.SetReferenced("tank/mid", 100),
		z2.SetReferenced("tank/mid2", 100),
	)
	t.Run("numeric comparison", func(t *testing.T) {
		got := names(ctx, t, api2, "tank", zfs.ListOptions{Depth: 1, SortAsc: []string{"referenced"}})
		if diff := cmp.Diff(rows("tank", "tank/small", "tank/mid", "tank/mid2", "tank/big"), got); diff != "" {
			t.Errorf("List(SortAsc referenced) (-want +got):\n%s", diff)
		}
	})
	t.Run("ties keep the default order and keys apply in order", func(t *testing.T) {
		got := names(ctx, t, api2, "tank", zfs.ListOptions{Depth: 1, SortAsc: []string{"referenced"}, SortDesc: []string{"name"}})
		if diff := cmp.Diff(rows("tank", "tank/small", "tank/mid2", "tank/mid", "tank/big"), got); diff != "" {
			t.Errorf("List(SortAsc referenced, SortDesc name) (-want +got):\n%s", diff)
		}
	})
	t.Run("byte order for text", func(t *testing.T) {
		got := names(ctx, t, api2, "tank", zfs.ListOptions{Depth: 1, SortDesc: []string{"name"}})
		if diff := cmp.Diff(rows("tank/small", "tank/mid2", "tank/mid", "tank/big", "tank"), got); diff != "" {
			t.Errorf("List(SortDesc name) (-want +got):\n%s", diff)
		}
	})
}
