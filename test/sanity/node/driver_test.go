package node_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Masterminds/semver/v3"
	"github.com/container-storage-interface/spec/lib/go/csi"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/Supporterino/tarn/internal/config"
	"github.com/Supporterino/tarn/internal/driver/base"
	"github.com/Supporterino/tarn/internal/node"
	"github.com/Supporterino/tarn/internal/node/nodetest"
)

// hostpathDriver is a test-only driver.Driver: base identity, a minimal hostpath controller and
// the node service over nodetest.
type hostpathDriver struct {
	id   csi.IdentityServer
	ctrl csi.ControllerServer
	node csi.NodeServer
}

func (d hostpathDriver) Identity() csi.IdentityServer     { return d.id }
func (d hostpathDriver) Controller() csi.ControllerServer { return d.ctrl }
func (d hostpathDriver) Node() csi.NodeServer             { return d.node }

// hostpathController creates one directory per volume under root.
type hostpathController struct {
	csi.UnimplementedControllerServer
	b    *base.Base
	root string
}

func (c *hostpathController) ControllerGetCapabilities(ctx context.Context, req *csi.ControllerGetCapabilitiesRequest) (*csi.ControllerGetCapabilitiesResponse, error) {
	return c.b.ControllerGetCapabilities(ctx, req)
}

// dir maps a volume id to its directory, replacing characters that are not path-safe.
func (c *hostpathController) dir(id string) string {
	safe := strings.Map(func(r rune) rune {
		if r == '/' || r == '\\' || r == 0 {
			return '_'
		}
		return r
	}, id)
	return filepath.Join(c.root, safe)
}

func validID(id string) bool { return id != "" && id != "." && id != ".." }

func (c *hostpathController) CreateVolume(_ context.Context, req *csi.CreateVolumeRequest) (*csi.CreateVolumeResponse, error) {
	name := req.GetName()
	if !validID(name) {
		return nil, status.Error(codes.InvalidArgument, "volume name is required")
	}
	dir := c.dir(name)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, status.Errorf(codes.Internal, "create volume directory: %v", err)
	}
	return &csi.CreateVolumeResponse{Volume: &csi.Volume{
		VolumeId:      name,
		CapacityBytes: req.GetCapacityRange().GetRequiredBytes(),
		VolumeContext: map[string]string{"node_attach_driver": "hostpath", "path": dir},
	}}, nil
}

func (c *hostpathController) DeleteVolume(_ context.Context, req *csi.DeleteVolumeRequest) (*csi.DeleteVolumeResponse, error) {
	id := req.GetVolumeId()
	if !validID(id) {
		return nil, status.Error(codes.InvalidArgument, "volume_id is required")
	}
	if err := os.RemoveAll(c.dir(id)); err != nil {
		return nil, status.Errorf(codes.Internal, "remove volume directory: %v", err)
	}
	return &csi.DeleteVolumeResponse{}, nil
}

func (c *hostpathController) ValidateVolumeCapabilities(_ context.Context, req *csi.ValidateVolumeCapabilitiesRequest) (*csi.ValidateVolumeCapabilitiesResponse, error) {
	id := req.GetVolumeId()
	if !validID(id) {
		return nil, status.Error(codes.InvalidArgument, "volume_id is required")
	}
	if _, err := os.Stat(c.dir(id)); err != nil {
		return nil, status.Errorf(codes.NotFound, "volume %q not found", id)
	}
	return &csi.ValidateVolumeCapabilitiesResponse{Confirmed: &csi.ValidateVolumeCapabilitiesResponse_Confirmed{
		VolumeContext:      req.GetVolumeContext(),
		VolumeCapabilities: req.GetVolumeCapabilities(),
		Parameters:         req.GetParameters(),
	}}, nil
}

// newDriver builds the test driver; volumes live in volRoot.
func newDriver(t *testing.T, volRoot string) hostpathDriver {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("driver: local-hostpath\n"), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	cfg, err := config.Load(path, func(string) string { return "" })
	if err != nil {
		t.Fatalf("config.Load(%q) = %v", path, err)
	}
	b, err := base.New(cfg, base.Options{
		Identity:           base.IdentityOptions{Name: "org.tarn.sanity.node", Version: "0.0.0-test"},
		CSIVersion:         semver.MustParse("1.5.0"),
		NodeDefaults:       node.FileCapabilities(),
		ControllerDefaults: base.GatedCapabilities{Always: []string{"CREATE_DELETE_VOLUME"}},
	})
	if err != nil {
		t.Fatalf("base.New() = %v", err)
	}

	// Root covers the harness's staging/target dirs and the volume dirs: all under the temp dir.
	host := nodetest.New(nodetest.Options{Root: os.TempDir()})
	svc, err := node.New(node.Options{
		Base: b, Mounter: host, Filesystem: host, Attachers: node.FileAttachers(),
		AssertCapabilities: func(caps []*csi.VolumeCapability, _ string) (bool, string) {
			return b.AssertCapabilities(caps, base.CapabilityRules{
				AllowBlock: false,
				FsTypes:    []string{"ext4", "xfs", "nfs", "cifs"},
				AccessModes: []string{
					"UNKNOWN", "SINGLE_NODE_WRITER", "SINGLE_NODE_MULTI_WRITER", "SINGLE_NODE_SINGLE_WRITER",
					"SINGLE_NODE_READER_ONLY", "MULTI_NODE_READER_ONLY", "MULTI_NODE_SINGLE_WRITER", "MULTI_NODE_MULTI_WRITER",
				},
			})
		},
	})
	if err != nil {
		t.Fatalf("node.New() = %v", err)
	}
	return hostpathDriver{id: b.Identity, ctrl: &hostpathController{b: b, root: volRoot}, node: svc}
}
