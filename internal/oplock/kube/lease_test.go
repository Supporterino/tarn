package kube

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"
	"time"
)

// TestLeaseName covers scenarios "Deterministic name" and "CSI name separates".
func TestLeaseName(t *testing.T) {
	t.Run("deterministic name", func(t *testing.T) {
		sum := sha256.Sum256([]byte("org.democratic-csi.nfs\x00volume_id_v1"))
		want := "tarn-lock-" + hex.EncodeToString(sum[:])[:20]
		got := LeaseName("org.democratic-csi.nfs", "volume_id_v1")
		if got != want {
			t.Errorf("LeaseName() = %q, want %q", got, want)
		}
		if len(got) != 30 {
			t.Errorf("len(LeaseName()) = %d, want 30", len(got))
		}
	})
	t.Run("csi name separates", func(t *testing.T) {
		a, b := LeaseName("a", "volume_id_v1"), LeaseName("b", "volume_id_v1")
		if a == b {
			t.Errorf("LeaseName(a, k) = LeaseName(b, k) = %q, want different", a)
		}
	})
}

func TestLeaseSeconds(t *testing.T) {
	tests := []struct {
		in   time.Duration
		want int32
	}{
		{60 * time.Second, 60},
		{1500 * time.Millisecond, 2},
		{time.Millisecond, 1},
	}
	for _, tc := range tests {
		if got := leaseSeconds(tc.in); got != tc.want {
			t.Errorf("leaseSeconds(%v) = %d, want %d", tc.in, got, tc.want)
		}
	}
}
