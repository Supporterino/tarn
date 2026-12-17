package node

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"github.com/google/go-cmp/cmp"
	"google.golang.org/protobuf/testing/protocmp"
)

func TestNewValidation(t *testing.T) { // scenario: Missing dependencies, Duplicate attacher
	h := newHost(t)
	b := newTestBase(t, "", "1.5.0", nil, nil)
	valid := func() Options {
		return Options{
			Base:               b,
			Mounter:            h.M,
			Filesystem:         h.FS,
			Attachers:          []Attacher{stubAttacher{name: "nfs"}},
			AssertCapabilities: func([]*csi.VolumeCapability, string) (bool, string) { return true, "" },
		}
	}
	tests := []struct {
		name    string
		mut     func(*Options)
		wantErr string // "" means success
	}{
		{"valid, nil logger", func(*Options) {}, ""},
		{"nil Base", func(o *Options) { o.Base = nil }, "Base"},
		{"nil Mounter", func(o *Options) { o.Mounter = nil }, "Mounter"},
		{"nil Filesystem", func(o *Options) { o.Filesystem = nil }, "Filesystem"},
		{"nil AssertCapabilities", func(o *Options) { o.AssertCapabilities = nil }, "AssertCapabilities"},
		{"no attachers", func(o *Options) { o.Attachers = nil }, "attacher"},
		{"nil attacher", func(o *Options) { o.Attachers = []Attacher{nil} }, "attacher"},
		{"duplicate attacher", func(o *Options) {
			o.Attachers = []Attacher{stubAttacher{name: "nfs"}, stubAttacher{name: "smb"}, stubAttacher{name: "nfs"}}
		}, "nfs"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			o := valid()
			tc.mut(&o)
			s, err := New(o)
			if tc.wantErr == "" {
				if err != nil || s == nil {
					t.Fatalf("New() = %v, %v, want a service and nil error", s, err)
				}
				if s.logger == nil {
					t.Error("New() left a nil logger, want a discarding one")
				}
				return
			}
			if s != nil {
				t.Errorf("New() service = %v, want nil", s)
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("New() error = %v, want one naming %q", err, tc.wantErr)
			}
		})
	}
}

func TestServiceAttacherLookup(t *testing.T) {
	h := newHost(t)
	s := newTestService(t, h, newTestBase(t, "", "1.5.0", nil, nil), func(o *Options) {
		o.Attachers = []Attacher{stubAttacher{name: "nfs"}, stubAttacher{name: "smb"}}
	})
	if a, ok := s.attacher("smb"); !ok || a.Name() != "smb" {
		t.Errorf("attacher(smb) = %v, %v, want the smb attacher", a, ok)
	}
	if _, ok := s.attacher("iscsi"); ok {
		t.Error("attacher(iscsi) found one, want none")
	}
}

func TestBlockPath(t *testing.T) {
	if got, want := blockPath("/stage//v1/"), "/stage//v1//block_device"; got != want {
		t.Errorf("blockPath() = %q, want %q (plain concatenation)", got, want)
	}
}

func TestNodeGetCapabilitiesDelegatesToBase(t *testing.T) { // scenario: Capabilities from base
	h := newHost(t)
	b := newTestBase(t, "", "1.5.0", nil, nil)
	s := newTestService(t, h, b)
	got, err := s.NodeGetCapabilities(context.Background(), &csi.NodeGetCapabilitiesRequest{})
	if err != nil {
		t.Fatalf("NodeGetCapabilities() error = %v", err)
	}
	var names []string
	for _, c := range got.GetCapabilities() {
		names = append(names, c.GetRpc().GetType().String())
	}
	want := []string{"STAGE_UNSTAGE_VOLUME", "GET_VOLUME_STATS", "SINGLE_NODE_MULTI_WRITER"}
	if diff := cmp.Diff(want, names); diff != "" {
		t.Errorf("NodeGetCapabilities() names (-want +got):\n%s", diff)
	}
	direct, err := b.NodeGetCapabilities(context.Background(), &csi.NodeGetCapabilitiesRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(direct, got, protocmp.Transform()); diff != "" {
		t.Errorf("NodeGetCapabilities() differs from base (-base +got):\n%s", diff)
	}
}

func TestNodeGetInfoDelegatesToBase(t *testing.T) { // scenario: Identity of node RPCs delegated to base
	h := newHost(t)
	b := newTestBase(t, "", "1.5.0", map[string]string{"CSI_NODE_ID": "node-7"}, nil)
	s := newTestService(t, h, b)
	got, err := s.NodeGetInfo(context.Background(), &csi.NodeGetInfoRequest{})
	if err != nil {
		t.Fatalf("NodeGetInfo() error = %v", err)
	}
	want, err := b.NodeGetInfo(context.Background(), &csi.NodeGetInfoRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(want, got, protocmp.Transform()); diff != "" {
		t.Errorf("NodeGetInfo() differs from base (-base +got):\n%s", diff)
	}
	if got.GetNodeId() != "node-7" {
		t.Errorf("NodeGetInfo() node id = %q, want node-7", got.GetNodeId())
	}
}

// TestRootOnlyTestsAreBehindBuildTag keeps `go test -race ./internal/node/...` runnable on macOS
// without root, network or real tools (docs/testing.md layers 1 and 4): the one test that runs
// real host tools is behind the integration and linux build tags, and the unit-test host is
// backed by a command.Fake rather than a real runner.
func TestRootOnlyTestsAreBehindBuildTag(t *testing.T) { // scenario: Darwin gate
	src, err := os.ReadFile("integration_linux_test.go")
	if err != nil {
		t.Fatalf("ReadFile(integration_linux_test.go) error = %v, want nil", err)
	}
	if first, _, _ := strings.Cut(string(src), "\n"); first != "//go:build integration && linux" {
		t.Errorf("integration_linux_test.go first line = %q, want the integration && linux build constraint", first)
	}
	if h := newHost(t); h.Fake == nil {
		t.Error("newHost() has no command.Fake, want unit tests to run no real tools")
	}
}
