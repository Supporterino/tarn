package base

import (
	"maps"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestNormalizedParameters(t *testing.T) {
	// Ported from src/driver/index.js getNormalizedParameters.
	tests := []struct {
		name, cfg, driver, inst string
		in, want                map[string]string
	}{
		{
			name: "scenario: Instance key leaves the extra key",
			cfg:  "driver: zfs-generic-nfs\ninstance_id: inst1\n",
			in:   map[string]string{"democratic-csi.org/inst1/k": "1", "fsType": "ext4"},
			want: map[string]string{"k": "1", "inst1/k": "1", "fsType": "ext4"},
		},
		{
			name: "scenario: Driver and base keys",
			cfg:  "driver: zfs-generic-nfs\n",
			in:   map[string]string{"democratic-csi.org/zfs-generic-nfs/a": "x", "democratic-csi.org/b": "y"},
			want: map[string]string{"a": "x", "zfs-generic-nfs/a": "x", "b": "y"},
		},
		{
			name: "scenario: Key matching instance and driver prefixes",
			cfg:  "driver: nfs1\ninstance_id: nfs1\n",
			in:   map[string]string{"democratic-csi.org/nfs1/k": "v"},
			want: map[string]string{"k": "v", "nfs1/k": "v"},
		},
		{
			name:   "explicit driver and instance override the config",
			cfg:    "driver: a\ninstance_id: b\n",
			driver: "d", inst: "i",
			in:   map[string]string{"democratic-csi.org/i/k": "1", "democratic-csi.org/b/k": "2"},
			want: map[string]string{"k": "1", "i/k": "1", "b/k": "2"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			b, err := New(loadConfig(t, tc.cfg), Options{})
			if err != nil {
				t.Fatal(err)
			}
			orig := maps.Clone(tc.in)
			got := b.NormalizedParameters(tc.in, tc.driver, tc.inst)
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("NormalizedParameters(%v) mismatch (-want +got):\n%s", tc.in, diff)
			}
			if diff := cmp.Diff(orig, tc.in); diff != "" {
				t.Errorf("scenario: Input not modified: input changed (-want +got):\n%s", diff)
			}
		})
	}
}

func TestNormalizedParameterValue(t *testing.T) {
	// Ported from src/driver/index.js getNormalizedParameterValue.
	b, err := New(loadConfig(t, "driver: nfs-client\ninstance_id: inst1\n"), Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Run("scenario: Most specific wins", func(t *testing.T) {
		params := map[string]string{
			"k": "0", "democratic-csi.org/k": "1",
			"democratic-csi.org/nfs-client/k": "2", "democratic-csi.org/inst1/k": "3",
		}
		for range 100 {
			if got, ok := b.NormalizedParameterValue(params, "k", "", ""); got != "3" || !ok {
				t.Fatalf("NormalizedParameterValue(%v, k) = %q, %v, want 3, true", params, got, ok)
			}
		}
	})
	t.Run("scenario: Prefixed beats plain", func(t *testing.T) {
		params := map[string]string{"k": "0", "democratic-csi.org/k": "1"}
		if got, ok := b.NormalizedParameterValue(params, "k", "", ""); got != "1" || !ok {
			t.Errorf("NormalizedParameterValue(%v, k) = %q, %v, want 1, true", params, got, ok)
		}
	})
	t.Run("missing key", func(t *testing.T) {
		if got, ok := b.NormalizedParameterValue(nil, "k", "", ""); got != "" || ok {
			t.Errorf("NormalizedParameterValue(nil, k) = %q, %v, want empty, false", got, ok)
		}
	})
}
