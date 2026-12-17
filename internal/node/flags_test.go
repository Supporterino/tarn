package node

import (
	"testing"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"github.com/google/go-cmp/cmp"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func mountCap(group string, flags ...string) *csi.VolumeCapability {
	return &csi.VolumeCapability{AccessType: &csi.VolumeCapability_Mount{
		Mount: &csi.VolumeCapability_MountVolume{MountFlags: flags, VolumeMountGroup: group},
	}}
}

func blockCap() *csi.VolumeCapability {
	return &csi.VolumeCapability{AccessType: &csi.VolumeCapability_Block{Block: &csi.VolumeCapability_BlockVolume{}}}
}

const mountGroupRPC = "service:\n  node:\n    capabilities:\n      rpc: [STAGE_UNSTAGE_VOLUME, GET_VOLUME_STATS, VOLUME_MOUNT_GROUP]\n"

func flagService(t *testing.T, yaml, version string) *Service {
	t.Helper()
	return newTestService(t, newHost(t), newTestBase(t, yaml, version, nil, nil))
}

func TestAssembleStageFlags(t *testing.T) {
	nfs := map[string]string{"node_attach_driver": "nfs"}
	tests := []struct {
		name    string
		yaml    string
		vcap    *csi.VolumeCapability
		vc      map[string]string
		secrets map[string]string
		want    []string
	}{
		{
			name:    "precedence", // scenario: Precedence
			yaml:    "node:\n  mount:\n    mount_flags: \"noatime,nfsvers=4\"\n",
			vcap:    mountCap("", "vers=4.1"),
			vc:      nfs,
			secrets: map[string]string{"mount_flags": "soft"},
			want:    []string{"vers=4.1", "noatime", "nfsvers=4", "soft", "defaults"},
		},
		{
			name:    "prefixed secret key", // scenario: Prefixed secret key
			vcap:    mountCap(""),
			vc:      map[string]string{"node_attach_driver": "nfs", "provisioner_driver": "nfs-client"},
			secrets: map[string]string{"democratic-csi.org/nfs-client/mount_flags": "hard"},
			want:    []string{"hard", "defaults"},
		},
		{
			name: "no access type is a mount with nothing set",
			yaml: "node:\n  mount:\n    mount_flags: noatime\n",
			vcap: &csi.VolumeCapability{},
			vc:   nfs,
			want: []string{"noatime", "defaults"},
		},
		{name: "nil capability", vcap: nil, vc: nfs, want: []string{"defaults"}},
		{name: "empty strings add nothing", yaml: "node:\n  mount:\n    mount_flags: \"\"\n", vcap: mountCap(""), vc: nfs,
			secrets: map[string]string{"mount_flags": ""}, want: []string{"defaults"}},
		{name: "objectivefs has no defaults", vcap: mountCap(""), vc: map[string]string{"node_attach_driver": "objectivefs"}, want: nil},
		{name: "oneclient keeps capability flags only", vcap: mountCap("", "ro"), vc: map[string]string{"node_attach_driver": "oneclient"}, want: []string{"ro"}},
		{name: "missing attach driver", vcap: mountCap(""), vc: nil, want: []string{"defaults"}},
		{name: "falsy config values", yaml: "node:\n  mount:\n    mount_flags: false\n", vcap: mountCap(""), vc: nfs, want: []string{"defaults"}},
		{name: "zero config value", yaml: "node:\n  mount:\n    mount_flags: 0\n", vcap: mountCap(""), vc: nfs, want: []string{"defaults"}},
		{name: "null config value", yaml: "node:\n  mount:\n    mount_flags: ~\n", vcap: mountCap(""), vc: nfs, want: []string{"defaults"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := flagService(t, tc.yaml, "1.5.0")
			got, err := s.assembleStageFlags(tc.vcap, tc.vc, tc.secrets)
			if err != nil {
				t.Fatalf("assembleStageFlags() error = %v, want nil", err)
			}
			if diff := cmp.Diff(tc.want, got.MountFlags); diff != "" {
				t.Errorf("assembleStageFlags() flags (-want +got):\n%s", diff)
			}
		})
	}
}

func TestAssembleStageFlagsDoesNotModifyRequest(t *testing.T) { // scenario: Precedence
	s := flagService(t, "node:\n  mount:\n    mount_flags: noatime\n", "1.5.0")
	vcap := mountCap("", "vers=4.1")
	got, err := s.assembleStageFlags(vcap, map[string]string{"node_attach_driver": "nfs"}, map[string]string{"mount_flags": "soft"})
	if err != nil {
		t.Fatal(err)
	}
	if n := len(vcap.GetMount().GetMountFlags()); n != 1 {
		t.Errorf("assembleStageFlags() left %d request flags, want 1", n)
	}
	got.MountFlags[0] = "changed"
	if vcap.GetMount().GetMountFlags()[0] != "vers=4.1" {
		t.Error("assembleStageFlags() result shares memory with the request")
	}
}

func TestAssembleStageFlagsBlock(t *testing.T) {
	s := flagService(t, "node:\n  mount:\n    mount_flags: noatime\n"+mountGroupRPC, "1.5.0")
	got, err := s.assembleStageFlags(blockCap(), map[string]string{"provisioner_driver": "nfs-client"},
		map[string]string{"democratic-csi.org/nfs-client/token": "t"})
	if err != nil {
		t.Fatal(err)
	}
	// NormalizedParameters also leaves "<driver>/<key>" behind, as upstream does.
	want := stageFlags{Secrets: map[string]string{"token": "t", "nfs-client/token": "t"}}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("assembleStageFlags(block) (-want +got):\n%s", diff)
	}
}

func TestAssembleStageFlagsConfigType(t *testing.T) { // scenario: Numeric config value
	for name, value := range map[string]string{
		"number":  "42",
		"float":   "1.5",
		"true":    "true",
		"list":    "[a, b]",
		"mapping": "{a: b}",
	} {
		t.Run(name, func(t *testing.T) {
			s := flagService(t, "node:\n  mount:\n    mount_flags: "+value+"\n", "1.5.0")
			_, err := s.assembleStageFlags(mountCap(""), map[string]string{"node_attach_driver": "nfs"}, nil)
			if status.Code(err) != codes.Internal || status.Convert(err).Message() != "node.mount.mount_flags: want a string" {
				t.Errorf("assembleStageFlags() error = %v, want INTERNAL node.mount.mount_flags: want a string", err)
			}
		})
	}
}

func TestAssembleStageFlagsVolumeMountGroup(t *testing.T) {
	tests := []struct {
		name    string
		yaml    string
		version string
		vcap    *csi.VolumeCapability
		want    string
	}{
		{"gated off by version", mountGroupRPC, "1.4.0", mountCap("2000"), ""}, // scenario: Gated off by version
		{"gated off by capability", "", "1.5.0", mountCap("2000"), ""},         // scenario: Gated off by capability
		{"allowed", mountGroupRPC, "1.5.0", mountCap("2000"), "2000"},
		{"allowed, later version", mountGroupRPC, "1.11.0", mountCap("2000"), "2000"},
		{"block ignores it", mountGroupRPC, "1.5.0", blockCap(), ""},
		{"none requested", mountGroupRPC, "1.5.0", mountCap(""), ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := flagService(t, tc.yaml, tc.version)
			got, err := s.assembleStageFlags(tc.vcap, map[string]string{"node_attach_driver": "smb"}, nil)
			if err != nil {
				t.Fatal(err)
			}
			if got.VolumeMountGroup != tc.want {
				t.Errorf("assembleStageFlags() VolumeMountGroup = %q, want %q", got.VolumeMountGroup, tc.want)
			}
		})
	}
}
