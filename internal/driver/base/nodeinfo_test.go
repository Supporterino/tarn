package base

import (
	"context"
	"errors"
	"testing"

	"github.com/container-storage-interface/spec/lib/go/csi"
)

func TestNodeGetInfo(t *testing.T) {
	host := func() (string, error) { return "host-b", nil }
	tests := []struct {
		name string
		env  map[string]string
		want string
	}{
		{"CSI_NODE_ID wins", map[string]string{"CSI_NODE_ID": "node-a"}, "node-a"},
		{"hostname fallback unset", nil, "host-b"},
		{"hostname fallback empty", map[string]string{"CSI_NODE_ID": ""}, "host-b"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			b, err := New(loadConfig(t, "driver: x\n"), Options{
				Hostname:  host,
				LookupEnv: func(k string) (string, bool) { v, ok := tc.env[k]; return v, ok },
			})
			if err != nil {
				t.Fatal(err)
			}
			got, err := b.NodeGetInfo(context.Background(), &csi.NodeGetInfoRequest{})
			if err != nil {
				t.Fatal(err)
			}
			if got.GetNodeId() != tc.want || got.GetMaxVolumesPerNode() != 0 {
				t.Errorf("NodeGetInfo = %q/%d, want %q/0", got.GetNodeId(), got.GetMaxVolumesPerNode(), tc.want)
			}
		})
	}
}

func TestNodeGetInfoHostnameError(t *testing.T) {
	boom := errors.New("boom")
	b, err := New(loadConfig(t, "driver: x\n"), Options{Hostname: func() (string, error) { return "", boom }})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.NodeGetInfo(context.Background(), &csi.NodeGetInfoRequest{}); !errors.Is(err, boom) {
		t.Errorf("NodeGetInfo hostname error = %v, want wrapping %v", err, boom)
	}
}
