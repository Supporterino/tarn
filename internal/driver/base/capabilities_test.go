package base

import (
	"bytes"
	"context"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"github.com/Masterminds/semver/v3"
	"github.com/container-storage-interface/spec/lib/go/csi"
)

func controllerNames(t *testing.T, b *Base) []string {
	t.Helper()
	resp, err := b.ControllerGetCapabilities(context.Background(), &csi.ControllerGetCapabilitiesRequest{})
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, c := range resp.Capabilities {
		out = append(out, c.GetRpc().GetType().String())
	}
	return out
}

func nodeNames(t *testing.T, b *Base) []string {
	t.Helper()
	resp, err := b.NodeGetCapabilities(context.Background(), &csi.NodeGetCapabilitiesRequest{})
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, c := range resp.Capabilities {
		out = append(out, c.GetRpc().GetType().String())
	}
	return out
}

func TestGatedCapabilitiesResolve(t *testing.T) {
	// scenario: Gates applied in order
	g := GatedCapabilities{Always: []string{"A"}, Gates: []Gate{{">=1.3.0", []string{"B"}}, {">=1.5.0", []string{"C"}}}}
	tests := []struct {
		version string
		want    []string
	}{
		{"1.2.0", []string{"A"}},
		{"1.3.0", []string{"A", "B"}},
		{"1.5.0", []string{"A", "B", "C"}},
		{"1.9.0", []string{"A", "B", "C"}},
	}
	for _, tc := range tests {
		t.Run(tc.version, func(t *testing.T) {
			got, err := g.Resolve(semver.MustParse(tc.version))
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("Resolve(%s) = %v, want %v", tc.version, got, tc.want)
			}
		})
	}
}

func TestGatedCapabilitiesBadConstraint(t *testing.T) {
	// scenario: Bad constraint
	g := GatedCapabilities{Gates: []Gate{{">>1", []string{"B"}}}}
	_, err := g.Resolve(semver.MustParse("1.5.0"))
	if err == nil || !strings.Contains(err.Error(), ">>1") {
		t.Errorf("Resolve with constraint >>1 error = %v, want one naming >>1", err)
	}
}

var (
	controllerDefaults = GatedCapabilities{
		Always: []string{"CREATE_DELETE_VOLUME", "LIST_VOLUMES", "GET_CAPACITY", "CREATE_DELETE_SNAPSHOT", "LIST_SNAPSHOTS", "CLONE_VOLUME", "EXPAND_VOLUME"},
		Gates:  []Gate{{">=1.3.0", []string{"GET_VOLUME"}}, {">=1.5.0", []string{"SINGLE_NODE_MULTI_WRITER"}}},
	}
	nodeDefaults = GatedCapabilities{
		Always: []string{"STAGE_UNSTAGE_VOLUME", "GET_VOLUME_STATS"},
		Gates:  []Gate{{">=1.5.0", []string{"SINGLE_NODE_MULTI_WRITER"}}},
	}
)

func TestControllerGatingTable(t *testing.T) {
	// scenario: Controller gating table (src/driver/controller-zfs/index.js constructor)
	tests := []struct {
		version string
		extra   []string
	}{
		{"1.2.0", nil},
		{"1.3.0", []string{"GET_VOLUME"}},
		{"1.5.0", []string{"GET_VOLUME", "SINGLE_NODE_MULTI_WRITER"}},
	}
	for _, tc := range tests {
		t.Run(tc.version, func(t *testing.T) {
			b, err := New(loadConfig(t, "driver: zfs-generic-nfs\n"), Options{CSIVersion: semver.MustParse(tc.version), ControllerDefaults: controllerDefaults})
			if err != nil {
				t.Fatal(err)
			}
			want := append(slices.Clone(controllerDefaults.Always), tc.extra...)
			if got := controllerNames(t, b); !slices.Equal(got, want) {
				t.Errorf("ControllerGetCapabilities(%s) = %v, want %v", tc.version, got, want)
			}
		})
	}
}

func TestNodeGatingTable(t *testing.T) {
	// scenario: Node gating table, Node defaults
	tests := []struct {
		version string
		want    []string
	}{
		{"1.2.0", []string{"STAGE_UNSTAGE_VOLUME", "GET_VOLUME_STATS"}},
		{"1.3.0", []string{"STAGE_UNSTAGE_VOLUME", "GET_VOLUME_STATS"}},
		{"1.5.0", []string{"STAGE_UNSTAGE_VOLUME", "GET_VOLUME_STATS", "SINGLE_NODE_MULTI_WRITER"}},
	}
	for _, tc := range tests {
		t.Run(tc.version, func(t *testing.T) {
			b, err := New(loadConfig(t, "driver: x\n"), Options{CSIVersion: semver.MustParse(tc.version), NodeDefaults: nodeDefaults})
			if err != nil {
				t.Fatal(err)
			}
			if got := nodeNames(t, b); !slices.Equal(got, tc.want) {
				t.Errorf("NodeGetCapabilities(%s) = %v, want %v", tc.version, got, tc.want)
			}
		})
	}
}

func TestConfiguredCapabilities(t *testing.T) {
	tests := []struct {
		name    string
		yaml    string
		ctrl    []string
		node    []string
		wantErr []string
	}{
		{
			name: "configured list",
			yaml: "service:\n  controller:\n    capabilities:\n      rpc: [CREATE_DELETE_VOLUME, EXPAND_VOLUME]\n  node:\n    capabilities:\n      rpc: [GET_VOLUME_STATS]\n",
			ctrl: []string{"CREATE_DELETE_VOLUME", "EXPAND_VOLUME"},
			node: []string{"GET_VOLUME_STATS"},
		},
		{
			name: "null list",
			yaml: "service:\n  controller:\n    capabilities:\n      rpc:\n  node:\n    capabilities:\n      rpc:\n",
			ctrl: []string{"UNKNOWN"},
			node: []string{"UNKNOWN"},
		},
		{
			name: "empty list",
			yaml: "service:\n  controller:\n    capabilities:\n      rpc: []\n  node:\n    capabilities:\n      rpc: []\n",
		},
		{
			name:    "scenario: Invalid capability name (controller)",
			yaml:    "service:\n  controller:\n    capabilities:\n      rpc: [NOT_A_CAP]\n",
			wantErr: []string{"NOT_A_CAP", "service.controller.capabilities.rpc"},
		},
		{
			name:    "scenario: Invalid capability name (node)",
			yaml:    "service:\n  node:\n    capabilities:\n      rpc: [NOT_A_CAP]\n",
			wantErr: []string{"NOT_A_CAP", "service.node.capabilities.rpc"},
		},
	}
	for _, tc := range tests {
		for _, v := range []string{"1.2.0", "1.5.0", "1.9.0"} {
			t.Run(tc.name+"/"+v, func(t *testing.T) {
				b, err := New(loadConfig(t, tc.yaml), Options{CSIVersion: semver.MustParse(v), ControllerDefaults: controllerDefaults, NodeDefaults: nodeDefaults})
				if len(tc.wantErr) > 0 {
					if err == nil {
						t.Fatal("New succeeded, want error")
					}
					for _, s := range tc.wantErr {
						if !strings.Contains(err.Error(), s) {
							t.Errorf("New error = %q, want it to contain %q", err, s)
						}
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				if tc.ctrl != nil || tc.node != nil || tc.name == "empty list" {
					if got := controllerNames(t, b); !slices.Equal(got, tc.ctrl) {
						t.Errorf("ControllerGetCapabilities = %v, want %v", got, tc.ctrl)
					}
					if got := nodeNames(t, b); !slices.Equal(got, tc.node) {
						t.Errorf("NodeGetCapabilities = %v, want %v", got, tc.node)
					}
				}
			})
		}
	}
}

func TestRemovedVolumeCondition(t *testing.T) { // scenario: VOLUME_CONDITION is accepted and dropped
	yaml := "service:\n  controller:\n    capabilities:\n      rpc: [CREATE_DELETE_VOLUME, VOLUME_CONDITION]\n  node:\n    capabilities:\n      rpc: [VOLUME_CONDITION, GET_VOLUME_STATS]\n"
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, nil))
	b, err := New(loadConfig(t, yaml), Options{CSIVersion: semver.MustParse("1.5.0"), Logger: logger})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := controllerNames(t, b), []string{"CREATE_DELETE_VOLUME"}; !slices.Equal(got, want) {
		t.Errorf("ControllerGetCapabilities = %v, want %v", got, want)
	}
	if got, want := nodeNames(t, b), []string{"GET_VOLUME_STATS"}; !slices.Equal(got, want) {
		t.Errorf("NodeGetCapabilities = %v, want %v", got, want)
	}
	const msg = "VOLUME_CONDITION was removed from the CSI spec and is not advertised"
	if n := strings.Count(buf.String(), msg); n != 2 {
		t.Errorf("warning logged %d times, want once per list (2):\n%s", n, buf.String())
	}
}
