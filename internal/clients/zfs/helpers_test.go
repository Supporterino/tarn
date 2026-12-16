package zfs

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestDatasetNameHelpers(t *testing.T) {
	tests := []struct {
		in                                string
		isSnap                            bool
		snap, dataset, pool, parent, leaf string
	}{
		{"tank/a/b@snap", true, "snap", "tank/a/b", "tank", "tank/a", "b@snap"},
		{"tank", false, "tank", "tank", "tank", "", "tank"},
		{"tank/a", false, "tank/a", "tank/a", "tank", "tank", "a"},
	}
	for _, tc := range tests {
		t.Run("scenario: Dataset name helpers/"+tc.in, func(t *testing.T) {
			got := []any{IsSnapshot(tc.in), ExtractSnapshotName(tc.in), ExtractDatasetName(tc.in),
				ExtractPool(tc.in), ExtractParentDatasetName(tc.in), ExtractLeafName(tc.in)}
			want := []any{tc.isSnap, tc.snap, tc.dataset, tc.pool, tc.parent, tc.leaf}
			for i := range got {
				if got[i] != want[i] {
					t.Errorf("helper #%d(%q) = %v, want %v", i, tc.in, got[i], want[i])
				}
			}
		})
	}
	t.Run("scenario: ErrorString", func(t *testing.T) {
		if got := ErrorString(nil); got != "" {
			t.Errorf("ErrorString(nil) = %q, want empty", got)
		}
		if got := ErrorString(errors.New("x")); got != "x" {
			t.Errorf("ErrorString(x) = %q, want x", got)
		}
	})
}

func TestPropertySets(t *testing.T) {
	t.Run("scenario: Fresh slices", func(t *testing.T) {
		for name, f := range map[string]func() []string{"zfs": DefaultZFSListProperties, "zpool": DefaultZpoolListProperties} {
			first := f()
			first[0] = "mutated"
			if got := f()[0]; got != "name" {
				t.Errorf("%s default properties [0] after mutation = %q, want name", name, got)
			}
		}
		if got, want := DefaultZFSListProperties(), strings.Fields("name used avail refer type mountpoint"); !slices.Equal(got, want) {
			t.Errorf("DefaultZFSListProperties() = %v, want %v", got, want)
		}
		if got, want := DefaultZpoolListProperties(), strings.Fields("name size allocated free cap health altroot"); !slices.Equal(got, want) {
			t.Errorf("DefaultZpoolListProperties() = %v, want %v", got, want)
		}
	})
	t.Run("scenario: User properties", func(t *testing.T) {
		if !IsUserProperty("democratic-csi:managed_resource") || IsUserProperty("refquota") {
			t.Errorf("IsUserProperty wrong for democratic-csi:managed_resource / refquota")
		}
	})
}

func TestGenerateZvolSize(t *testing.T) {
	tests := []struct {
		capacity int64
		bs       string
		want     int64
	}{
		{1000000000, "16K", 1000013824},
		{24576, "16k", 32768},
		{1073741824, "8192", 1073741824},
	}
	for _, tc := range tests {
		t.Run("scenario: Zvol size/"+tc.bs, func(t *testing.T) {
			got, err := GenerateZvolSize(tc.capacity, tc.bs)
			if err != nil || got != tc.want {
				t.Errorf("GenerateZvolSize(%d, %q) = %d, %v, want %d", tc.capacity, tc.bs, got, err, tc.want)
			}
		})
	}
}

func TestZvolBlockSizeNames(t *testing.T) {
	names := map[string]int64{
		"512": 512, "1024": 1024, "1k": 1024, "2048": 2048, "2k": 2048, "4096": 4096, "4k": 4096,
		"8192": 8192, "8k": 8192, "16384": 16384, "16k": 16384, "32768": 32768, "32k": 32768,
		"65536": 65536, "64k": 65536, "131072": 131072, "128k": 131072, "64K": 65536,
	}
	for name, bs := range names {
		t.Run("scenario: Zvol block size names/"+name, func(t *testing.T) {
			// A capacity of one block plus one byte rounds down then up to two blocks.
			got, err := GenerateZvolSize(bs+1, name)
			if err != nil || got != 2*bs {
				t.Errorf("GenerateZvolSize(%d, %q) = %d, %v, want %d", bs+1, name, got, err, 2*bs)
			}
		})
	}
	t.Run("scenario: Zvol block size names/unknown", func(t *testing.T) {
		_, err := GenerateZvolSize(1073741824, "1M")
		if err == nil || !strings.Contains(err.Error(), "1M") {
			t.Errorf("GenerateZvolSize(1G, 1M) error = %v, want one containing 1M", err)
		}
	})
}
