package zfstest

import (
	"context"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/Supporterino/tarn/internal/clients/zfs"
)

func TestZpoolViews(t *testing.T) {
	ctx := context.Background()
	z := New(Options{}, Pool{Name: "tank", Size: 10 * gib}, Pool{Name: "arch", Size: gib})
	var api zfs.API = z
	mustOK(t,
		api.Create(ctx, "tank/v1", zfs.CreateOptions{Size: gib}),
		api.Create(ctx, "tank/v2", zfs.CreateOptions{Size: gib, Properties: map[string]string{"refreservation": "0"}}),
	)

	t.Run("scenario: Space accounting, Thick and thin volumes", func(t *testing.T) {
		res, err := api.ZpoolList(ctx, []string{"tank"}, []string{"name", "allocated", "free", "size"})
		if err != nil {
			t.Fatal(err)
		}
		want := [][]string{{"tank", "1073741824", "9663676416", "10737418240"}}
		if diff := cmp.Diff(want, res.Rows); diff != "" {
			t.Errorf("ZpoolList(tank) rows (-want +got):\n%s", diff)
		}
	})
	t.Run("scenario: Pool fields, defaults and order", func(t *testing.T) {
		res, err := api.ZpoolList(ctx, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		if diff := cmp.Diff(zfs.DefaultZpoolListProperties(), res.Properties); diff != "" {
			t.Errorf("Properties (-want +got):\n%s", diff)
		}
		want := [][]string{
			{"arch", "1073741824", "0", "1073741824", "0", "ONLINE", "-"},
			{"tank", "10737418240", "1073741824", "9663676416", "10", "ONLINE", "-"},
		}
		if diff := cmp.Diff(want, res.Rows); diff != "" {
			t.Errorf("ZpoolList() rows (-want +got):\n%s", diff)
		}
		if got := res.Indexed[1]["cap"]; got != "10" {
			t.Errorf("Indexed[1][cap] = %q, want 10", got)
		}
	})
	t.Run("alloc is allocated", func(t *testing.T) {
		res, err := api.ZpoolList(ctx, []string{"tank"}, []string{"alloc"})
		if err != nil || res.Rows[0][0] != "1073741824" {
			t.Errorf("ZpoolList(alloc) = %v, %v, want 1073741824", res.Rows, err)
		}
	})
	t.Run("scenario: Unknown pool", func(t *testing.T) {
		_, err := api.ZpoolList(ctx, []string{"nope"}, nil)
		checkFailure(t, err, zfs.OpZpoolList, nil, "cannot open 'nope': no such pool")
		_, err = api.ZpoolGet(ctx, []string{"tank", "nope"}, nil)
		checkFailure(t, err, zfs.OpZpoolGet, nil, "cannot open 'nope': no such pool")
	})
	t.Run("ZpoolGet", func(t *testing.T) {
		got, err := api.ZpoolGet(ctx, []string{"tank"}, []string{"size", "alloc", "health"})
		if err != nil {
			t.Fatal(err)
		}
		want := map[string]map[string]zfs.Property{"tank": {
			"size":      {Value: "10737418240", Source: "-"},
			"allocated": {Value: "1073741824", Source: "-"},
			"health":    {Value: "ONLINE", Source: "-"},
		}}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("ZpoolGet() (-want +got):\n%s", diff)
		}
	})
	t.Run("ZpoolGet all pools and properties", func(t *testing.T) {
		got, err := api.ZpoolGet(ctx, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 2 || len(got["arch"]) != 7 || got["arch"]["free"].Value != "1073741824" || got["tank"]["cap"].Value != "10" {
			t.Errorf("ZpoolGet(all) = %v, want both pools with 7 properties", got)
		}
	})
	t.Run("scenario: ZpoolStatus", func(t *testing.T) {
		for pool, want := range map[string]string{"tank": "ONLINE", "": "ONLINE", "nope": "UNKNOWN"} {
			got, err := api.ZpoolStatus(ctx, pool)
			if err != nil || got != want {
				t.Errorf("ZpoolStatus(%q) = %q, %v, want %q", pool, got, err, want)
			}
		}
	})
	t.Run("injected failures", func(t *testing.T) {
		z.FailNext(zfs.OpZpoolList, "tank", "cannot open 'tank': pool is busy")
		_, err := api.ZpoolList(ctx, []string{"tank"}, nil)
		checkFailure(t, err, zfs.OpZpoolList, nil, "pool is busy")
		z.FailNext(zfs.OpZpoolStatus, "tank", "cannot open 'tank': pool is busy")
		if got, err := api.ZpoolStatus(ctx, "tank"); err != nil || got != "UNKNOWN" {
			t.Errorf("ZpoolStatus(injected) = %q, %v, want UNKNOWN, nil", got, err)
		}
		cancelled, cancel := context.WithCancel(ctx)
		cancel()
		if got, err := api.ZpoolStatus(cancelled, "tank"); err != nil || got != "UNKNOWN" {
			t.Errorf("ZpoolStatus(cancelled ctx) = %q, %v, want UNKNOWN, nil", got, err)
		}
		if got, err := api.ZpoolStatus(ctx, "tank"); err != nil || got != "ONLINE" {
			t.Errorf("second ZpoolStatus() = %q, %v, want ONLINE", got, err)
		}
	})
}
