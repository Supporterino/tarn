package node

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/Supporterino/tarn/internal/command"
)

func nfsContext() map[string]string { return map[string]string{"node_attach_driver": "nfs"} }

func newPublishService(t *testing.T, h *host, mut ...func(*Options)) *Service {
	t.Helper()
	return newTestService(t, h, newTestBase(t, "", "1.5.0", nil, nil), mut...)
}

func publish(s *Service, staging, target string, vcap *csi.VolumeCapability, ro bool, vc map[string]string) (*csi.NodePublishVolumeResponse, error) {
	return s.NodePublishVolume(context.Background(), &csi.NodePublishVolumeRequest{
		VolumeId: "v1", StagingTargetPath: staging, TargetPath: target,
		VolumeCapability: vcap, Readonly: ro, VolumeContext: vc,
	})
}

func wantStatus(t *testing.T, err error, code codes.Code, msg string) {
	t.Helper()
	if status.Code(err) != code || status.Convert(err).Message() != msg {
		t.Errorf("error = %v, want %v %q", err, code, msg)
	}
}

func TestNodePublishVolumeValidation(t *testing.T) { // scenario: Publish argument validation
	tests := []struct {
		name string
		req  *csi.NodePublishVolumeRequest
		want string
	}{
		{"Missing volume id", &csi.NodePublishVolumeRequest{TargetPath: "/t", VolumeCapability: mountCap("")}, "missing volume_id"},
		{"Missing target path", &csi.NodePublishVolumeRequest{VolumeId: "v1", VolumeCapability: mountCap("")}, "missing target_path"},
		{"Missing capability", &csi.NodePublishVolumeRequest{VolumeId: "v1", TargetPath: "/t"}, "missing capability"},
		{"Unknown attach driver", &csi.NodePublishVolumeRequest{
			VolumeId: "v1", TargetPath: "/t", StagingTargetPath: "/s", VolumeCapability: mountCap(""),
			VolumeContext: map[string]string{"node_attach_driver": "foo"},
		}, "unknown/unsupported node_attach_driver: foo"},
		{"Missing attach driver", &csi.NodePublishVolumeRequest{
			VolumeId: "v1", TargetPath: "/t", StagingTargetPath: "/s", VolumeCapability: mountCap(""),
			VolumeContext: map[string]string{"x": "y"},
		}, "unknown/unsupported node_attach_driver: undefined"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := newHost(t) // strict: any command fails the test
			s := newPublishService(t, h, func(o *Options) {
				o.AssertCapabilities = func([]*csi.VolumeCapability, string) (bool, string) {
					t.Error("AssertCapabilities was called by NodePublishVolume")
					return false, "no"
				}
			})
			_, err := s.NodePublishVolume(context.Background(), tc.req)
			wantStatus(t, err, codes.InvalidArgument, tc.want)
		})
	}
}

func TestNodePublishVolumeTarget(t *testing.T) {
	t.Run("Block target file", func(t *testing.T) { // scenario: Publish target preparation, Publish bind mount
		root := t.TempDir()
		staging, target := "/stage/v1", filepath.Join(root, "pods/p1/dev/v1")
		parent := filepath.Dir(target)
		h := newHost(t)
		h.Fake.Expect(
			exRes(command.Result{Stdout: []byte(parent + "\n")}, "dirname", target),
			ex("mkdir", "-p", "-m", "0750", parent),
			ex("touch", target),
			findmntMountpoint(staging+"/block_device", mountJSON("dev[/sdb]", staging+"/block_device", "devtmpfs")),
			findmntMountpoint(target, notFound),
			ex("mount", "--bind", "-o", "defaults", staging+"/block_device", target),
		)
		if _, err := publish(newPublishService(t, h), staging, target, blockCap(), false, nfsContext()); err != nil {
			t.Errorf("NodePublishVolume() error = %v, want nil", err)
		}
	})
	t.Run("Block target existing parent and no staging path", func(t *testing.T) { // scenario: Publish target preparation
		dir := t.TempDir()
		target := dir + "/v1"
		touch := newHost(t)
		touch.Fake.Expect(exRes(command.Result{Stdout: []byte(dir + "\n")}, "dirname", target), ex("touch", target))
		s := newPublishService(t, touch)
		_, err := publish(s, "", target, blockCap(), false, nfsContext())
		wantStatus(t, err, codes.FailedPrecondition, "only staged configurations are valid")
	})
	t.Run("No staging path", func(t *testing.T) { // scenario: Publish requires staging
		target := filepath.Join(t.TempDir(), "t")
		h := newHost(t)
		h.Fake.Expect(ex("mkdir", "-p", "-m", "0750", target))
		_, err := publish(newPublishService(t, h), "", target, mountCap(""), false, nfsContext())
		wantStatus(t, err, codes.FailedPrecondition, "only staged configurations are valid")
	})
	t.Run("Not staged", func(t *testing.T) { // scenario: Publish requires staging
		target := t.TempDir()
		h := newHost(t)
		h.Fake.Expect(findmntMountpoint("/stage/v1", notFound))
		_, err := publish(newPublishService(t, h), "/stage/v1", target, mountCap(""), false, nfsContext())
		wantStatus(t, err, codes.FailedPrecondition, "staging path is not mounted: /stage/v1")
	})
	t.Run("Mkdir error is wrapped", func(t *testing.T) { // scenario: Publish target preparation
		target := filepath.Join(t.TempDir(), "t")
		h := newHost(t)
		h.Fake.Expect(exRes(exit(1, "mkdir: denied"), "mkdir", "-p", "-m", "0750", target))
		_, err := publish(newPublishService(t, h), "/s", target, mountCap(""), false, nfsContext())
		var ee *command.ExitError
		if !errors.As(err, &ee) {
			t.Errorf("NodePublishVolume() error = %v, want a wrapped *command.ExitError", err)
		}
	})
}

func TestNodePublishVolumeBind(t *testing.T) {
	const staging = "/stage/v1"
	t.Run("Read-only publish", func(t *testing.T) { // scenario: Publish bind mount
		target := t.TempDir()
		h := newHost(t)
		h.Fake.Expect(
			findmntMountpoint(staging, mountJSON("10.0.0.1:/export/v1", staging, "nfs")),
			findmntMountpoint(target, notFound),
			ex("mount", "--bind", "-o", "noatime,defaults,ro", staging, target),
		)
		if _, err := publish(newPublishService(t, h), staging, target, mountCap("", "noatime"), true, nfsContext()); err != nil {
			t.Errorf("NodePublishVolume() error = %v, want nil", err)
		}
	})
	t.Run("No access type", func(t *testing.T) { // scenario: Publish bind mount
		target := t.TempDir()
		h := newHost(t)
		h.Fake.Expect(
			findmntMountpoint(staging, mountJSON("10.0.0.1:/export/v1", staging, "nfs")),
			findmntMountpoint(target, notFound),
			ex("mount", "--bind", "-o", "defaults", staging, target),
		)
		if _, err := publish(newPublishService(t, h), staging, target, &csi.VolumeCapability{}, false, nfsContext()); err != nil {
			t.Errorf("NodePublishVolume() error = %v, want nil", err)
		}
	})
	t.Run("Block publish read-only", func(t *testing.T) { // scenario: Publish bind mount
		dir := t.TempDir()
		target := dir + "/v1"
		bp := staging + "/block_device"
		h := newHost(t)
		h.Fake.Expect(
			exRes(command.Result{Stdout: []byte(dir + "\n")}, "dirname", target),
			ex("touch", target),
			findmntMountpoint(bp, mountJSON("dev[/sdb]", bp, "devtmpfs")),
			findmntMountpoint(target, notFound),
			ex("mount", "--bind", "-o", "defaults,ro", bp, target),
		)
		if _, err := publish(newPublishService(t, h), staging, target, blockCap(), true, nfsContext()); err != nil {
			t.Errorf("NodePublishVolume() error = %v, want nil", err)
		}
	})
	t.Run("Bind mount error is wrapped", func(t *testing.T) { // scenario: Publish bind mount
		target := t.TempDir()
		h := newHost(t)
		h.Fake.Expect(
			findmntMountpoint(staging, mountJSON("x:/y", staging, "nfs")),
			findmntMountpoint(target, notFound),
			exRes(exit(32, "mount: failed"), "mount", "--bind", "-o", "defaults", staging, target),
		)
		_, err := publish(newPublishService(t, h), staging, target, mountCap(""), false, nfsContext())
		var ee *command.ExitError
		if !errors.As(err, &ee) {
			t.Errorf("NodePublishVolume() error = %v, want a wrapped *command.ExitError", err)
		}
	})
}

func TestNodePublishVolumeIdempotency(t *testing.T) {
	const staging, src = "/stage/v1", "10.0.0.1:/export/v1"
	t.Run("Repeat publish", func(t *testing.T) { // scenario: Publish idempotency
		target := t.TempDir()
		h := newHost(t)
		h.Fake.Expect(
			findmntMountpoint(staging, mountJSON(src, staging, "nfs")),
			findmntMountpoint(target, mountJSON(src, target, "nfs")),
			findmntMountpoint(staging, mountJSON(src, staging, "nfs")),
			findmntSourceAt(src, target, mountJSON(src, target, "nfs")),
		)
		if _, err := publish(newPublishService(t, h), staging, target, mountCap(""), false, nfsContext()); err != nil {
			t.Errorf("NodePublishVolume() error = %v, want nil", err)
		}
	})
	t.Run("Wrong source", func(t *testing.T) { // scenario: Publish idempotency
		target := t.TempDir()
		h := newHost(t)
		h.Fake.Expect(
			findmntMountpoint(staging, mountJSON(src, staging, "nfs")),
			findmntMountpoint(target, mountJSON("other:/x", target, "nfs")),
			findmntMountpoint(staging, mountJSON(src, staging, "nfs")),
			findmntSourceAt(src, target, notFound),
		)
		_, err := publish(newPublishService(t, h), staging, target, mountCap(""), false, nfsContext())
		wantStatus(t, err, codes.FailedPrecondition,
			"it appears "+src+" is already mounted at "+target+", should be "+staging)
	})
	t.Run("Repeat block publish", func(t *testing.T) { // scenario: Publish idempotency
		dir := t.TempDir()
		target := dir + "/v1"
		bp := staging + "/block_device"
		h := newHost(t)
		h.Fake.Expect(
			exRes(command.Result{Stdout: []byte(dir + "\n")}, "dirname", target),
			ex("touch", target),
			findmntMountpoint(bp, mountJSON("dev[/sdb]", bp, "devtmpfs")),
			findmntMountpoint(target, mountJSON("dev[/sdb]", target, "devtmpfs")),
			findmntSourceAt("dev", target, mountJSON("dev[/sdb]", target, "devtmpfs")),
		)
		if _, err := publish(newPublishService(t, h), staging, target, blockCap(), false, nfsContext()); err != nil {
			t.Errorf("NodePublishVolume() error = %v, want nil", err)
		}
	})
}

func TestNodePublishVolumeFileAttachers(t *testing.T) { // scenario: Publish for file attachers; scenario: Publish each file attacher
	for _, name := range []string{"nfs", "smb", "lustre", "hostpath"} {
		t.Run(name, func(t *testing.T) {
			const staging = "/stage/v1"
			target := t.TempDir()
			h := newHost(t)
			h.Fake.Expect(
				findmntMountpoint(staging, mountJSON("src", staging, "fs")),
				findmntMountpoint(target, notFound),
				ex("mount", "--bind", "-o", "defaults", staging, target),
			)
			s := newPublishService(t, h, func(o *Options) { o.Attachers = FileAttachers() })
			vc := map[string]string{"node_attach_driver": name}
			if _, err := publish(s, staging, target, mountCap(""), false, vc); err != nil {
				t.Errorf("NodePublishVolume(%s) error = %v, want nil", name, err)
			}
		})
	}
}
