package base

import (
	"strings"
	"testing"

	"google.golang.org/grpc/status"

	"github.com/Supporterino/tarn/internal/tmpl"
)

func TestVolumeID(t *testing.T) {
	// Ported from src/driver/index.js getVolumeIdFromCall.
	t.Run("scenario: Config template and hash", func(t *testing.T) {
		cfg := "_private:\n  csi:\n    volume:\n      idTemplate: '{{ name }}'\n      idHash:\n        strategy: MD5\n"
		b, err := New(loadConfig(t, cfg), Options{Renderer: tmpl.NewRenderer()})
		if err != nil {
			t.Fatal(err)
		}
		got, err := b.VolumeID("a", nil)
		if err != nil || got != "0cc175b9c0f1b6a831c399e269772661" {
			t.Errorf(`VolumeID("a") = %q, %v, want 0cc175b9c0f1b6a831c399e269772661`, got, err)
		}
	})
	t.Run("scenario: No private settings", func(t *testing.T) {
		b, err := New(loadConfig(t, "driver: x\n"), Options{})
		if err != nil {
			t.Fatal(err)
		}
		got, err := b.VolumeID("pvc-1", nil)
		if err != nil || got != "pvc-1" {
			t.Errorf(`VolumeID("pvc-1") = %q, %v, want pvc-1`, got, err)
		}
	})
	t.Run("scenario: Non-string template", func(t *testing.T) {
		b, err := New(loadConfig(t, "_private:\n  csi:\n    volume:\n      idTemplate: 123\n"), Options{})
		if err != nil {
			t.Fatal(err)
		}
		_, err = b.VolumeID("pvc-1", nil)
		if err == nil || !strings.Contains(err.Error(), "_private.csi.volume.idTemplate") {
			t.Fatalf("VolumeID error = %v, want one naming _private.csi.volume.idTemplate", err)
		}
		if _, ok := status.FromError(err); ok {
			t.Errorf("VolumeID error %v is a status error, want a plain error", err)
		}
	})
	t.Run("non-string strategy", func(t *testing.T) {
		b, err := New(loadConfig(t, "_private:\n  csi:\n    volume:\n      idHash:\n        strategy: true\n"), Options{})
		if err != nil {
			t.Fatal(err)
		}
		if _, err = b.VolumeID("pvc-1", nil); err == nil || !strings.Contains(err.Error(), "idHash.strategy") {
			t.Errorf("VolumeID error = %v, want one naming idHash.strategy", err)
		}
	})
}
