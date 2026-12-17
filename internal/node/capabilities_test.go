package node

import (
	"testing"

	"github.com/Masterminds/semver/v3"
	"github.com/google/go-cmp/cmp"
)

func TestFileCapabilitiesGating(t *testing.T) { // scenario: Gating
	always := []string{"STAGE_UNSTAGE_VOLUME", "GET_VOLUME_STATS"}
	tests := []struct {
		version string
		want    []string
	}{
		{"1.4.0", always},
		{"1.5.0", append(append([]string(nil), always...), "SINGLE_NODE_MULTI_WRITER")},
	}
	for _, tc := range tests {
		got, err := FileCapabilities().Resolve(semver.MustParse(tc.version))
		if err != nil {
			t.Fatalf("Resolve(%s) error = %v", tc.version, err)
		}
		if diff := cmp.Diff(tc.want, got); diff != "" {
			t.Errorf("Resolve(%s) (-want +got):\n%s", tc.version, diff)
		}
	}
}

func TestFileCapabilitiesFreshValue(t *testing.T) { // scenario: Fresh value
	first := FileCapabilities()
	first.Always = append(first.Always, "EXPAND_VOLUME")
	first.Always[0] = "changed"
	first.Gates[0].Add[0] = "changed"
	got, err := FileCapabilities().Resolve(semver.MustParse("1.5.0"))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"STAGE_UNSTAGE_VOLUME", "GET_VOLUME_STATS", "SINGLE_NODE_MULTI_WRITER"}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("FileCapabilities() after a caller changed an earlier value (-want +got):\n%s", diff)
	}
}
