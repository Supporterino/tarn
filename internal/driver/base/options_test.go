package base

import "testing"

func zfsOverlay(v any) map[string]any {
	return map[string]any{"zfs": map[string]any{"zvolBlocksize": v}}
}

func blocksize(t *testing.T, b *Base, overlays []map[string]any) any {
	t.Helper()
	v, _ := b.MergedOptions(overlays).Get("zfs.zvolBlocksize")
	return v
}

func TestMergedOptions(t *testing.T) {
	// Ported from src/driver/index.js getMergedDriverOptions.
	b, err := New(loadConfig(t, "zfs:\n  zvolBlocksize: 16K\n  datasetParentName: tank/k8s\n"), Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Run("scenario: Allow-listed key applied", func(t *testing.T) {
		evil := map[string]any{"zfs": map[string]any{"zvolBlocksize": "32K", "datasetParentName": "evil"}}
		c := b.MergedOptions([]map[string]any{evil, {}})
		if v, _ := c.Get("zfs.zvolBlocksize"); v != "32K" {
			t.Errorf("zfs.zvolBlocksize = %v, want 32K", v)
		}
		if v, _ := c.Get("zfs.datasetParentName"); v != "tank/k8s" {
			t.Errorf("zfs.datasetParentName = %v, want tank/k8s", v)
		}
	})
	t.Run("scenario: Last overlay wins", func(t *testing.T) {
		if got := blocksize(t, b, []map[string]any{zfsOverlay("32K"), zfsOverlay("64K")}); got != "64K" {
			t.Errorf("zfs.zvolBlocksize = %v, want 64K", got)
		}
	})
	t.Run("scenario: Base config untouched", func(t *testing.T) {
		_ = blocksize(t, b, []map[string]any{zfsOverlay("32K")})
		if got := blocksize(t, b, nil); got != "16K" {
			t.Errorf("MergedOptions(nil) zfs.zvolBlocksize = %v, want 16K", got)
		}
		if v, _ := b.cfg.Get("zfs.zvolBlocksize"); v != "16K" {
			t.Errorf("original zfs.zvolBlocksize = %v, want 16K", v)
		}
	})
	t.Run("literal dotted key", func(t *testing.T) {
		if got := blocksize(t, b, []map[string]any{{"zfs.zvolBlocksize": "8K"}}); got != "8K" {
			t.Errorf("zfs.zvolBlocksize = %v, want 8K", got)
		}
	})
	t.Run("present nil counts", func(t *testing.T) {
		c := b.MergedOptions([]map[string]any{zfsOverlay(nil)})
		if v, ok := c.Get("zfs.zvolBlocksize"); !ok || v != nil {
			t.Errorf("zfs.zvolBlocksize = %v, %v, want nil, true", v, ok)
		}
	})
	t.Run("scenario: Missing zfs section created", func(t *testing.T) {
		nb, err := New(loadConfig(t, "driver: x\n"), Options{})
		if err != nil {
			t.Fatal(err)
		}
		if got := blocksize(t, nb, []map[string]any{zfsOverlay("8K")}); got != "8K" {
			t.Errorf("zfs.zvolBlocksize = %v, want 8K", got)
		}
	})
}
