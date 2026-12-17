package node

import (
	"context"
	"strings"
	"testing"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"github.com/google/go-cmp/cmp"

	"github.com/Supporterino/tarn/internal/command"
)

func TestFileAttachersRegisteredNames(t *testing.T) { // scenario: Registered names
	var names []string
	for _, a := range FileAttachers() {
		names = append(names, a.Name())
	}
	if diff := cmp.Diff([]string{"nfs", "smb", "lustre", "hostpath"}, names); diff != "" {
		t.Errorf("FileAttachers() names (-want +got):\n%s", diff)
	}
	a, b := FileAttachers(), FileAttachers()
	if len(a) != 4 || len(b) != 4 {
		t.Fatalf("FileAttachers() lengths = %d, %d, want 4", len(a), len(b))
	}
}

// stageCase is one end-to-end stage over the file attachers.
type stageCase struct {
	name    string
	yaml    string
	version string
	vcap    *csi.VolumeCapability
	vc      map[string]string
	secrets map[string]string
	expect  func(staging string) []command.Expectation // the host commands, in order
}

func TestFileAttachersStageArgv(t *testing.T) {
	smbCtx := map[string]string{"node_attach_driver": "smb", "server": "nas.local", "share": "v1"}
	fsMount := func(fsType string) *csi.VolumeCapability {
		return &csi.VolumeCapability{AccessType: &csi.VolumeCapability_Mount{
			Mount: &csi.VolumeCapability_MountVolume{FsType: fsType}}}
	}
	// mountSeq is findmnt (not mounted) then mount -t <fs> -o <opts> <dev> <staging>.
	mountSeq := func(dev, fsType, opts string) func(string) []command.Expectation {
		return func(st string) []command.Expectation {
			return []command.Expectation{
				findmntSourceAt(dev, st, notFound),
				argvExp("mount", "-t", fsType, "-o", opts, dev, st),
			}
		}
	}
	// blockSeq is the block bind: findmnt, touch, mount --bind.
	blockSeq := func(dev string) func(string) []command.Expectation {
		return func(st string) []command.Expectation {
			target := st + "/block_device"
			return []command.Expectation{
				findmntSourceAt("dev", target, notFound),
				argvExp("touch", target),
				argvExp("mount", "--bind", "-o", "defaults", dev, target),
			}
		}
	}
	hostSeq := func(path string) func(string) []command.Expectation {
		return func(st string) []command.Expectation {
			return []command.Expectation{findmntMountpoint(st, notFound), argvExp("mount", "--bind", path, st)}
		}
	}
	nfsC := func(server, share string) map[string]string {
		return map[string]string{"node_attach_driver": "nfs", "server": server, "share": share}
	}
	lustreC := map[string]string{"node_attach_driver": "lustre", "server": "10.1.1.1@tcp", "share": "/fs1/v1"}
	hostC := func(path string) map[string]string {
		return map[string]string{"node_attach_driver": "hostpath", "path": path}
	}
	tests := []stageCase{
		{name: "nfs mount", vcap: mountCap("", "nfsvers=4"), vc: nfsC("nas.local", "/mnt/tank/k8s/v1"), // scenario: nfs stage argv
			expect: mountSeq("nas.local:/mnt/tank/k8s/v1", "nfs", "nfsvers=4,defaults")},
		{name: "nfs4 fs type kept", vcap: fsMount("nfs4"), vc: nfsC("nas.local", "/v1"), // scenario: nfs4 fs type kept
			expect: mountSeq("nas.local:/v1", "nfs4", "defaults")},
		{name: "nfs missing server", vcap: mountCap(""), vc: map[string]string{"node_attach_driver": "nfs", "share": "/export/v1"}, // scenario: Missing server
			expect: mountSeq("undefined:/export/v1", "nfs", "defaults")},
		{name: "nfs block", vcap: blockCap(), vc: nfsC("nas.local", "/v1"), expect: blockSeq("nas.local:/v1")},
		{name: "lustre mount", vcap: mountCap(""), vc: lustreC, // scenario: lustre stage argv
			expect: mountSeq("10.1.1.1@tcp:/fs1/v1", "lustre", "defaults")},
		{name: "lustre block", vcap: blockCap(), vc: lustreC, expect: blockSeq("10.1.1.1@tcp:/fs1/v1")},
		{name: "smb guest", vcap: mountCap(""), vc: smbCtx, // scenario: smb stage argv as guest
			expect: mountSeq("//nas.local/v1", "cifs", "defaults,guest")},
		{name: "smb username present", vcap: mountCap(""), vc: smbCtx, // scenario: Username present
			secrets: map[string]string{"mount_flags": "username=u1,password=s3cr3t"},
			expect:  mountSeq("//nas.local/v1", "cifs", "username=u1,password=s3cr3t,defaults")},
		{name: "smb guest already present", vcap: mountCap("", " GUEST "), vc: smbCtx, // scenario: Guest already present
			expect: mountSeq("//nas.local/v1", "cifs", " GUEST ,defaults")},
		{name: "smb gid from fsGroup", yaml: mountGroupRPC, vcap: mountCap("2000"), vc: smbCtx, // scenario: gid from fsGroup
			expect: mountSeq("//nas.local/v1", "cifs", "defaults,guest,gid=2000")},
		{name: "smb gid gated off by version", yaml: mountGroupRPC, version: "1.4.0", vcap: mountCap("2000"), vc: smbCtx,
			expect: mountSeq("//nas.local/v1", "cifs", "defaults,guest")},
		{name: "smb gid gated off by capabilities", vcap: mountCap("2000"), vc: smbCtx,
			expect: mountSeq("//nas.local/v1", "cifs", "defaults,guest")},
		{name: "smb block", vcap: blockCap(), vc: smbCtx, expect: blockSeq("//nas.local/v1")}, // scenario: Block smb
		{name: "hostpath mount", vcap: mountCap(""), vc: hostC("/var/lib/csi-local/v1"), // scenario: First hostpath stage
			expect: hostSeq("/var/lib/csi-local/v1")},
		{name: "hostpath ignores config flags", yaml: "node:\n  mount:\n    mount_flags: noatime\n", vcap: mountCap("", "ro"), // scenario: No mount flags used
			vc: hostC("/p"), expect: hostSeq("/p")},
		{name: "hostpath block", vcap: blockCap(), vc: hostC("/p"), expect: hostSeq("/p")},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := newHost(t)
			staging := t.TempDir()
			h.Fake.Expect(tc.expect(staging)...)
			version := tc.version
			if version == "" {
				version = "1.5.0"
			}
			s := newTestService(t, h, newTestBase(t, tc.yaml, version, nil, nil), func(o *Options) { o.Attachers = FileAttachers() })
			if _, err := s.NodeStageVolume(context.Background(), stageReq(staging, tc.vcap, tc.vc, tc.secrets)); err != nil {
				t.Fatalf("NodeStageVolume() error = %v, want nil", err)
			}
		})
	}
}

func TestFileAttachersIdempotentRepeat(t *testing.T) { // scenario: Repeat hostpath stage, Idempotent repeat
	tests := []struct {
		name   string
		vcap   *csi.VolumeCapability
		vc     map[string]string
		expect func(st string) command.Expectation
	}{
		{"nfs", mountCap(""), map[string]string{"node_attach_driver": "nfs", "server": "s", "share": "/x"},
			func(st string) command.Expectation { return findmntSourceAt("s:/x", st, mountJSON("s:/x", st, "nfs")) }},
		{"smb", mountCap(""), map[string]string{"node_attach_driver": "smb", "server": "s", "share": "x"},
			func(st string) command.Expectation {
				return findmntSourceAt("//s/x", st, mountJSON("//s/x", st, "cifs"))
			}},
		{"lustre", mountCap(""), map[string]string{"node_attach_driver": "lustre", "server": "s", "share": "/x"},
			func(st string) command.Expectation {
				return findmntSourceAt("s:/x", st, mountJSON("s:/x", st, "lustre"))
			}},
		{"hostpath", mountCap(""), map[string]string{"node_attach_driver": "hostpath", "path": "/p"},
			func(st string) command.Expectation { return findmntMountpoint(st, mountJSON("/p", st, "none")) }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := newHost(t)
			staging := t.TempDir()
			h.Fake.Expect(tc.expect(staging))
			s := newTestService(t, h, newTestBase(t, "", "1.5.0", nil, nil), func(o *Options) { o.Attachers = FileAttachers() })
			if _, err := s.NodeStageVolume(context.Background(), stageReq(staging, tc.vcap, tc.vc, nil)); err != nil {
				t.Fatalf("NodeStageVolume() error = %v, want nil", err)
			}
		})
	}
}

func TestSMBStageRecordedArgvAndLogs(t *testing.T) { // scenario: Recorded argv and logs
	h := newHost(t)
	staging := t.TempDir()
	vc := map[string]string{"node_attach_driver": "smb", "server": "nas.local", "share": "v1"}
	secrets := map[string]string{"mount_flags": "username=u1,password=s3cr3t"}
	h.Fake.Expect(findmntSourceAt("//nas.local/v1", staging, notFound),
		argvExp("mount", "-t", "cifs", "-o", "username=u1,password=s3cr3t,defaults", "//nas.local/v1", staging))
	// h's mounter is the real one and shares the capture logger with the service
	s := newTestService(t, h, newTestBase(t, "", "1.5.0", nil, nil), func(o *Options) { o.Attachers = FileAttachers() })
	if _, err := s.NodeStageVolume(context.Background(), stageReq(staging, mountCap(""), vc, secrets)); err != nil {
		t.Fatalf("NodeStageVolume() error = %v, want nil", err)
	}
	var mountArgv []string
	for _, c := range h.Fake.Calls() {
		if c.Cmd.Name == "mount" {
			mountArgv = append([]string{c.Cmd.Name}, c.Cmd.Args...)
		}
	}
	if !strings.Contains(strings.Join(mountArgv, " "), "password=s3cr3t") {
		t.Errorf("mount argv = %v, want the password in -o", mountArgv)
	}
	if !h.Log.Contains("password=redacted") {
		t.Error("no log record shows password=redacted")
	}
	for _, r := range h.Log.Records() {
		if strings.Contains(r.Message+r.Attrs, "s3cr3t") {
			t.Errorf("log record leaks the secret: %q %q", r.Message, r.Attrs)
		}
	}
}
