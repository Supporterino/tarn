package node

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"github.com/google/go-cmp/cmp"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/Supporterino/tarn/internal/command"
	"github.com/Supporterino/tarn/internal/driver/base"
)

// argvExp expects argv and succeeds.
func argvExp(argv ...string) command.Expectation { return command.Expectation{Argv: argv} }

// mkdirExp expects the staging directory creation.
func mkdirExp(dir string) command.Expectation { return argvExp("mkdir", "-p", "-m", "0750", dir) }

// stageReq is a NodeStageVolume request with volume id v1.
func stageReq(staging string, vcap *csi.VolumeCapability, vc, secrets map[string]string) *csi.NodeStageVolumeRequest {
	return &csi.NodeStageVolumeRequest{
		VolumeId: "v1", StagingTargetPath: staging, VolumeCapability: vcap,
		VolumeContext: vc, Secrets: secrets,
	}
}

// fileService is a Service with the file attachers over h and a default base.
func fileService(t *testing.T, h *host, mut ...func(*Options)) *Service {
	t.Helper()
	mut = append([]func(*Options){func(o *Options) { o.Attachers = FileAttachers() }}, mut...)
	return newTestService(t, h, newTestBase(t, "", "1.5.0", nil, nil), mut...)
}

var nfsCtx = map[string]string{"node_attach_driver": "nfs", "server": "10.0.0.1", "share": "/export/v1"}

func TestNodeStageVolumeValidation(t *testing.T) { // scenario: Stage argument validation
	tests := []struct {
		name string
		req  *csi.NodeStageVolumeRequest
		want string
	}{
		{"missing volume_id", stageReq("/s", mountCap(""), nfsCtx, nil), "missing volume_id"},
		{"missing staging path", stageReq("", mountCap(""), nfsCtx, nil), "missing staging_target_path"},
		{"missing capability", stageReq("/s", nil, nfsCtx, nil), "missing capability"},
	}
	tests[0].req.VolumeId = ""
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := fileService(t, newHost(t)) // the strict Fake fails on any call
			_, err := s.NodeStageVolume(context.Background(), tc.req)
			if status.Code(err) != codes.InvalidArgument || status.Convert(err).Message() != tc.want {
				t.Errorf("NodeStageVolume() error = %v, want InvalidArgument %q", err, tc.want)
			}
		})
	}
}

func TestNodeStageVolumeDerivedContext(t *testing.T) { // scenario: Derived from memory under csi-sanity
	ctx := context.Background()
	env := map[string]string{"CSI_SANITY": "1"}
	cache := base.NewVolumeContextCache(func(k string) (string, bool) { v, ok := env[k]; return v, ok }, nil)
	if err := cache.Set(ctx, "v1", map[string]string{"node_attach_driver": "hostpath", "path": "/data/v1"}); err != nil {
		t.Fatal(err)
	}
	h := newHost(t)
	staging := t.TempDir()
	h.Fake.Expect(findmntMountpoint(staging, notFound), argvExp("mount", "--bind", "/data/v1", staging))
	s := newTestService(t, h, newTestBase(t, "", "1.5.0", env, cache), func(o *Options) { o.Attachers = FileAttachers() })
	if _, err := s.NodeStageVolume(ctx, stageReq(staging, mountCap(""), nil, nil)); err != nil {
		t.Fatalf("NodeStageVolume() error = %v, want nil", err)
	}
}

func TestNodeStageVolumeNoDerivationSource(t *testing.T) { // scenario: No derivation source
	h := newHost(t)
	staging := filepath.Join(t.TempDir(), "stage")
	h.Fake.Expect(mkdirExp(staging))
	_, err := fileService(t, h).NodeStageVolume(context.Background(), stageReq(staging, mountCap(""), nil, nil))
	if want := "unknown/unsupported node_attach_driver: undefined"; status.Code(err) != codes.InvalidArgument || status.Convert(err).Message() != want {
		t.Errorf("NodeStageVolume() error = %v, want InvalidArgument %q", err, want)
	}
}

func TestNodeStageVolumeRejectedCapability(t *testing.T) { // scenario: Rejected capability
	s := fileService(t, newHost(t), func(o *Options) {
		o.AssertCapabilities = func([]*csi.VolumeCapability, string) (bool, string) { return false, "invalid access_type block" }
	})
	_, err := s.NodeStageVolume(context.Background(), stageReq(t.TempDir(), blockCap(), nfsCtx, nil))
	if want := "invalid capability: invalid access_type block"; status.Code(err) != codes.InvalidArgument || status.Convert(err).Message() != want {
		t.Errorf("NodeStageVolume() error = %v, want InvalidArgument %q", err, want)
	}
}

func TestNodeStageVolumeNodeManualAssertion(t *testing.T) { // scenario: node-manual passes the attach driver
	tests := []struct {
		name string
		vc   map[string]string
		want string
	}{
		{"node-manual", map[string]string{"provisioner_driver": "node-manual", "node_attach_driver": "nfs"}, "nfs"},
		{"other provisioner", map[string]string{"provisioner_driver": "nfs-client", "node_attach_driver": "nfs"}, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var got []string
			s := fileService(t, newHost(t), func(o *Options) {
				o.AssertCapabilities = func(_ []*csi.VolumeCapability, nad string) (bool, string) {
					got = append(got, nad)
					return false, "stop" // stops before any command runs
				}
			})
			_, _ = s.NodeStageVolume(context.Background(), stageReq(t.TempDir(), mountCap(""), tc.vc, nil))
			if diff := cmp.Diff([]string{tc.want}, got); diff != "" {
				t.Errorf("assert node attach driver (-want +got):\n%s", diff)
			}
		})
	}
}

func TestNodeStageVolumeUnknownAttachDriver(t *testing.T) { // scenario: Unknown attach driver after mkdir
	h := newHost(t)
	staging := filepath.Join(t.TempDir(), "stage")
	h.Fake.Expect(mkdirExp(staging))
	vc := map[string]string{"node_attach_driver": "iscsi"}
	_, err := fileService(t, h).NodeStageVolume(context.Background(), stageReq(staging, mountCap(""), vc, nil))
	if want := "unknown/unsupported node_attach_driver: iscsi"; status.Code(err) != codes.InvalidArgument || status.Convert(err).Message() != want {
		t.Errorf("NodeStageVolume() error = %v, want InvalidArgument %q", err, want)
	}
}

func TestNodeStageVolumeMount(t *testing.T) {
	ctx := context.Background()
	src := "10.0.0.1:/export/v1"
	t.Run("existing staging directory", func(t *testing.T) { // scenario: Existing staging directory
		h := newHost(t)
		staging := t.TempDir()
		h.Fake.Expect(findmntSourceAt(src, staging, mountJSON(src, staging, "nfs")))
		if _, err := fileService(t, h).NodeStageVolume(ctx, stageReq(staging, mountCap(""), nfsCtx, nil)); err != nil {
			t.Fatalf("NodeStageVolume() error = %v, want nil", err)
		}
	})
	t.Run("first stage mounts", func(t *testing.T) { // scenario: First stage mounts
		h := newHost(t)
		staging := filepath.Join(t.TempDir(), "stage")
		h.Fake.Expect(mkdirExp(staging), findmntSourceAt(src, staging, notFound),
			argvExp("mount", "-t", "nfs", "-o", "defaults", src, staging))
		resp, err := fileService(t, h).NodeStageVolume(ctx, stageReq(staging, mountCap(""), nfsCtx, nil))
		if err != nil || resp == nil {
			t.Fatalf("NodeStageVolume() = %v, %v, want an empty response", resp, err)
		}
	})
	t.Run("idempotent repeat", func(t *testing.T) { // scenario: Idempotent repeat
		h := newHost(t)
		staging := t.TempDir()
		h.Fake.Expect(findmntSourceAt(src, staging, mountJSON(src, staging, "nfs")))
		if _, err := fileService(t, h).NodeStageVolume(ctx, stageReq(staging, mountCap(""), nfsCtx, nil)); err != nil {
			t.Fatalf("NodeStageVolume() error = %v, want nil", err)
		}
	})
	t.Run("xfs fs type requested", func(t *testing.T) { // scenario: xfs fs type requested
		h := newHost(t)
		staging := t.TempDir()
		vcap := &csi.VolumeCapability{AccessType: &csi.VolumeCapability_Mount{Mount: &csi.VolumeCapability_MountVolume{FsType: "xfs"}}}
		h.Fake.Expect(findmntSourceAt(src, staging, notFound),
			argvExp("mount", "-t", "xfs", "-o", "defaults,nouuid", src, staging))
		if _, err := fileService(t, h).NodeStageVolume(ctx, stageReq(staging, vcap, nfsCtx, nil)); err != nil {
			t.Fatalf("NodeStageVolume() error = %v, want nil", err)
		}
	})
	t.Run("mount failure is wrapped", func(t *testing.T) {
		h := newHost(t)
		staging := t.TempDir()
		h.Fake.Expect(findmntSourceAt(src, staging, notFound),
			command.Expectation{Argv: []string{"mount", "-t", "nfs", "-o", "defaults", src, staging}, Result: exit(32, "denied")})
		_, err := fileService(t, h).NodeStageVolume(ctx, stageReq(staging, mountCap(""), nfsCtx, nil))
		if err == nil || status.Code(err) != codes.Unknown {
			t.Errorf("NodeStageVolume() error = %v, want a plain wrapped error", err)
		}
	})
	t.Run("vfat gets gid", func(t *testing.T) {
		h := newHost(t)
		staging := t.TempDir()
		s := newTestService(t, h, newTestBase(t, mountGroupRPC, "1.5.0", nil, nil), func(o *Options) { o.Attachers = FileAttachers() })
		vcap := &csi.VolumeCapability{AccessType: &csi.VolumeCapability_Mount{Mount: &csi.VolumeCapability_MountVolume{FsType: "vfat", VolumeMountGroup: "2000"}}}
		h.Fake.Expect(findmntSourceAt(src, staging, notFound),
			argvExp("mount", "-t", "vfat", "-o", "defaults,gid=2000", src, staging))
		if _, err := s.NodeStageVolume(ctx, stageReq(staging, vcap, nfsCtx, nil)); err != nil {
			t.Fatalf("NodeStageVolume() error = %v, want nil", err)
		}
	})
}

func TestNodeStageVolumeBlock(t *testing.T) { // scenario: Block stage of an nfs device
	ctx := context.Background()
	src := "10.0.0.1:/export/v1"
	t.Run("binds the device", func(t *testing.T) {
		h := newHost(t)
		staging := t.TempDir()
		target := staging + "/block_device"
		h.Fake.Expect(findmntSourceAt("dev", target, notFound), argvExp("touch", target),
			argvExp("mount", "--bind", "-o", "defaults", src, target))
		if _, err := fileService(t, h).NodeStageVolume(ctx, stageReq(staging, blockCap(), nfsCtx, nil)); err != nil {
			t.Fatalf("NodeStageVolume() error = %v, want nil", err)
		}
	})
	t.Run("repeat", func(t *testing.T) {
		h := newHost(t)
		staging := t.TempDir()
		target := staging + "/block_device"
		h.Fake.Expect(findmntSourceAt("dev", target, mountJSON("dev", target, "nfs")))
		if _, err := fileService(t, h).NodeStageVolume(ctx, stageReq(staging, blockCap(), nfsCtx, nil)); err != nil {
			t.Fatalf("NodeStageVolume() error = %v, want nil", err)
		}
	})
}

func TestNodeStageVolumeSecretsNeverLogged(t *testing.T) { // scenario: Secrets never logged, Captured logs
	h := newHost(t)
	staging := t.TempDir()
	secrets := map[string]string{"mount_flags": "username=u1,password=s3cr3t"}
	vc := map[string]string{"node_attach_driver": "smb", "server": "nas.local", "share": "v1"}
	h.Fake.Expect(findmntSourceAt("//nas.local/v1", staging, notFound),
		argvExp("mount", "-t", "cifs", "-o", "username=u1,password=s3cr3t,defaults", "//nas.local/v1", staging))
	if _, err := fileService(t, h).NodeStageVolume(context.Background(), stageReq(staging, mountCap(""), vc, secrets)); err != nil {
		t.Fatalf("NodeStageVolume() error = %v, want nil", err)
	}
	for _, r := range h.Log.Records() {
		if strings.Contains(r.Message, "s3cr3t") || strings.Contains(r.Attrs, "s3cr3t") {
			t.Errorf("log record leaks the secret: %q %q", r.Message, r.Attrs)
		}
	}
	if !h.Log.Contains("password=redacted") {
		t.Error("no log record shows password=redacted, want the mounter's executing line")
	}
}
