package zfstest

import (
	"context"
	"testing"

	"github.com/Supporterino/tarn/internal/clients/zfs"
)

func TestSendReceive(t *testing.T) {
	ctx := context.Background()
	setup := func(t *testing.T) (*ZFS, zfs.API) {
		t.Helper()
		z := newTank(Options{}, 10*gib)
		var api zfs.API = z
		mustOK(t,
			api.Create(ctx, "tank/a", zfs.CreateOptions{Properties: map[string]string{"democratic-csi:managed_resource": "true"}}),
			z.SetReferenced("tank/a", 4096),
			api.Snapshot(ctx, "tank/a@s", zfs.SnapshotOptions{}),
		)
		return z, api
	}

	t.Run("scenario: Detached copy", func(t *testing.T) {
		_, api := setup(t)
		mustOK(t, api.Create(ctx, "tank/d", zfs.CreateOptions{}), api.Destroy(ctx, "tank/d", zfs.DestroyOptions{}))
		mustOK(t, api.SendReceive(ctx, "tank/a@s", []string{"-p"}, "tank/c", []string{"-u"}))
		if got := prop(ctx, t, api, "tank/c", "origin").Value; got != "-" {
			t.Errorf("origin of tank/c = %q, want -", got)
		}
		if got := prop(ctx, t, api, "tank/c@s", "type").Value; got != "snapshot" {
			t.Errorf("type of tank/c@s = %q, want snapshot", got)
		}
		if got := prop(ctx, t, api, "tank/c", "referenced").Value; got != "4096" {
			t.Errorf("referenced of tank/c = %q, want 4096", got)
		}
		if got := prop(ctx, t, api, "tank/c", "democratic-csi:managed_resource"); got.Value != "-" || got.Source != "-" {
			t.Errorf("user property on tank/c = %+v, want unset", got)
		}
		if got := prop(ctx, t, api, "tank/a@s", "clones").Value; got != "-" {
			t.Errorf("clones of tank/a@s = %q, want -", got)
		}
		mustOK(t, api.Destroy(ctx, "tank/a@s", zfs.DestroyOptions{}))
	})
	t.Run("scenario: Destination exists", func(t *testing.T) {
		_, api := setup(t)
		mustOK(t, api.Create(ctx, "tank/c", zfs.CreateOptions{}))
		err := api.SendReceive(ctx, "tank/a@s", nil, "tank/c", nil)
		checkFailure(t, err, zfs.OpSendReceive, zfs.ErrExists, "destination 'tank/c' exists\nmust specify -F to overwrite it")
	})
	t.Run("scenario: Missing source", func(t *testing.T) {
		_, api := setup(t)
		for _, src := range []string{"tank/a@nope", "tank/nope@s", "tank/a"} {
			err := api.SendReceive(ctx, src, nil, "tank/c", nil)
			checkFailure(t, err, zfs.OpSendReceive, zfs.ErrNotExist, "cannot open '"+src+"': dataset does not exist")
		}
	})
	t.Run("missing target parent", func(t *testing.T) {
		z, api := setup(t)
		err := api.SendReceive(ctx, "tank/a@s", nil, "tank/p/c", nil)
		checkFailure(t, err, zfs.OpSendReceive, zfs.ErrNotExist, "cannot open 'tank/p': dataset does not exist")
		if z.has("tank/p/c") {
			t.Error("tank/p/c exists after the failed receive")
		}
	})
	t.Run("volumes keep size and sparseness", func(t *testing.T) {
		z := newTank(Options{}, 10*gib)
		var api zfs.API = z
		mustOK(t,
			api.Create(ctx, "tank/thick", zfs.CreateOptions{Size: gib}),
			api.Create(ctx, "tank/thin", zfs.CreateOptions{Size: gib, Sparse: true}),
			api.Snapshot(ctx, "tank/thick@s", zfs.SnapshotOptions{}),
			api.Snapshot(ctx, "tank/thin@s", zfs.SnapshotOptions{}),
			api.SendReceive(ctx, "tank/thick@s", nil, "tank/thick2", nil),
			api.SendReceive(ctx, "tank/thin@s", nil, "tank/thin2", nil),
		)
		for _, c := range []struct{ name, prop, want string }{
			{"tank/thick2", "type", "volume"},
			{"tank/thick2", "volsize", "1073741824"},
			{"tank/thick2@s", "volsize", "1073741824"},
			{"tank/thick2", "refreservation", "1073741824"},
			{"tank/thin2", "volsize", "1073741824"},
			{"tank/thin2", "refreservation", "0"},
		} {
			if got := prop(ctx, t, api, c.name, c.prop).Value; got != zfs.Value(c.want) {
				t.Errorf("Get(%s, %s) = %q, want %q", c.name, c.prop, got, c.want)
			}
		}
		if got := prop(ctx, t, api, "tank", "used").Value; got != "2147483648" {
			t.Errorf("used(tank) = %q, want 2147483648 (two thick volumes)", got)
		}
	})
	t.Run("out of space for a thick volume", func(t *testing.T) {
		z := newTank(Options{}, gib+mib)
		var api zfs.API = z
		mustOK(t, api.Create(ctx, "tank/v", zfs.CreateOptions{Size: gib}), api.Snapshot(ctx, "tank/v@s", zfs.SnapshotOptions{}))
		err := api.SendReceive(ctx, "tank/v@s", nil, "tank/w", nil)
		checkFailure(t, err, zfs.OpSendReceive, nil, "out of space")
		if z.has("tank/w") {
			t.Error("tank/w exists after the failed receive")
		}
	})
	t.Run("injected failure", func(t *testing.T) {
		z, api := setup(t)
		z.FailNext(zfs.OpSendReceive, "tank/c", "cannot receive: dataset is busy")
		err := api.SendReceive(ctx, "tank/a@s", nil, "tank/c", nil)
		checkFailure(t, err, zfs.OpSendReceive, zfs.ErrBusy, "dataset is busy")
		if z.has("tank/c") {
			t.Error("tank/c exists after the injected failure")
		}
	})
}
