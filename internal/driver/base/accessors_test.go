package base

import (
	"testing"

	"github.com/Masterminds/semver/v3"
)

func TestHasNodeCapability(t *testing.T) {
	configured := "service:\n  node:\n    capabilities:\n      rpc: [STAGE_UNSTAGE_VOLUME, VOLUME_MOUNT_GROUP]\n"
	tests := []struct {
		name    string
		yaml    string
		version string
		cap     string
		want    bool
	}{
		// scenario: Configured node capabilities
		{"configured present", configured, "1.5.0", "VOLUME_MOUNT_GROUP", true},
		{"configured absent", configured, "1.5.0", "VOLUME_CONDITION", false},
		// scenario: Default node capabilities
		{"default gated on", "driver: x\n", "1.5.0", "SINGLE_NODE_MULTI_WRITER", true},
		{"default gated off", "driver: x\n", "1.4.0", "SINGLE_NODE_MULTI_WRITER", false},
		{"default always", "driver: x\n", "1.4.0", "GET_VOLUME_STATS", true},
		{"default absent", "driver: x\n", "1.5.0", "VOLUME_MOUNT_GROUP", false},
		// scenario: Unknown name
		{"unknown name", "driver: x\n", "1.5.0", "NOT_A_CAPABILITY", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			b, err := New(loadConfig(t, tc.yaml), Options{CSIVersion: semver.MustParse(tc.version), NodeDefaults: nodeDefaults})
			if err != nil {
				t.Fatal(err)
			}
			if got := b.HasNodeCapability(tc.cap); got != tc.want {
				t.Errorf("HasNodeCapability(%q) = %v, want %v", tc.cap, got, tc.want)
			}
		})
	}
}

func TestConfigAndCSIVersion(t *testing.T) {
	// scenario: Version and config
	cfg := loadConfig(t, "driver: x\n")
	b, err := New(cfg, Options{CSIVersion: semver.MustParse("1.5.0"), NodeDefaults: nodeDefaults})
	if err != nil {
		t.Fatal(err)
	}
	if b.Config() != cfg {
		t.Errorf("Config() = %p, want %p", b.Config(), cfg)
	}
	if got := b.CSIVersion().String(); got != "1.5.0" {
		t.Errorf("CSIVersion() = %s, want 1.5.0", got)
	}
}

func TestCSIVersionNil(t *testing.T) {
	b, err := New(loadConfig(t, "driver: x\n"), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if got := b.CSIVersion(); got != nil {
		t.Errorf("CSIVersion() = %v, want nil", got)
	}
}
