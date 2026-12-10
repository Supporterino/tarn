package base

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"github.com/google/go-cmp/cmp"
	"google.golang.org/protobuf/testing/protocmp"

	"github.com/Supporterino/tarn/internal/config"
)

func loadConfig(t *testing.T, yaml string) *config.Config {
	t.Helper()
	path := filepath.Join(t.TempDir(), "driver.yaml")
	if err := os.WriteFile(path, []byte(yaml), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(path, func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func svcCap(t csi.PluginCapability_Service_Type) *csi.PluginCapability {
	return &csi.PluginCapability{Type: &csi.PluginCapability_Service_{Service: &csi.PluginCapability_Service{Type: t}}}
}

func expCap(t csi.PluginCapability_VolumeExpansion_Type) *csi.PluginCapability {
	return &csi.PluginCapability{Type: &csi.PluginCapability_VolumeExpansion_{VolumeExpansion: &csi.PluginCapability_VolumeExpansion{Type: t}}}
}

func TestGetPluginInfo(t *testing.T) {
	id, err := NewIdentity(loadConfig(t, "driver: nfs-client\n"), IdentityOptions{Name: "org.democratic-csi.nfs", Version: "0.2.0"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := id.GetPluginInfo(context.Background(), &csi.GetPluginInfoRequest{})
	if err != nil {
		t.Fatal(err)
	}
	want := &csi.GetPluginInfoResponse{
		Name:          "org.democratic-csi.nfs",
		VendorVersion: "0.2.0",
		Manifest:      map[string]string{"product": "tarn", "compatible_with": "democratic-csi 1.9.5"},
	}
	if diff := cmp.Diff(want, got, protocmp.Transform()); diff != "" {
		t.Errorf("GetPluginInfo plugin info values and manifest (-want +got):\n%s", diff)
	}
}

func TestGetPluginCapabilities(t *testing.T) {
	tests := []struct {
		name string
		yaml string
		opts IdentityOptions
		want []*csi.PluginCapability
	}{
		{
			name: "from config",
			yaml: `driver: nfs-client
service:
  identity:
    capabilities:
      service: [CONTROLLER_SERVICE, VOLUME_ACCESSIBILITY_CONSTRAINTS]
      volume_expansion: [OFFLINE]
`,
			want: []*csi.PluginCapability{
				svcCap(csi.PluginCapability_Service_CONTROLLER_SERVICE),
				svcCap(csi.PluginCapability_Service_VOLUME_ACCESSIBILITY_CONSTRAINTS),
				expCap(csi.PluginCapability_VolumeExpansion_OFFLINE),
			},
		},
		{
			name: "defaults",
			yaml: "driver: nfs-client\n",
			want: []*csi.PluginCapability{
				svcCap(csi.PluginCapability_Service_CONTROLLER_SERVICE),
				expCap(csi.PluginCapability_VolumeExpansion_ONLINE),
			},
		},
		{
			name: "empty list",
			yaml: `driver: nfs-client
service:
  identity:
    capabilities:
      volume_expansion: []
`,
			want: []*csi.PluginCapability{svcCap(csi.PluginCapability_Service_CONTROLLER_SERVICE)},
		},
		{
			name: "null list uses default",
			yaml: `driver: nfs-client
service:
  identity:
    capabilities:
      service: null
`,
			want: []*csi.PluginCapability{
				svcCap(csi.PluginCapability_Service_CONTROLLER_SERVICE),
				expCap(csi.PluginCapability_VolumeExpansion_ONLINE),
			},
		},
		{
			name: "driver defaults",
			yaml: "driver: nfs-client\n",
			opts: IdentityOptions{
				DefaultService:         []string{"VOLUME_ACCESSIBILITY_CONSTRAINTS"},
				DefaultVolumeExpansion: []string{"OFFLINE"},
			},
			want: []*csi.PluginCapability{
				svcCap(csi.PluginCapability_Service_VOLUME_ACCESSIBILITY_CONSTRAINTS),
				expCap(csi.PluginCapability_VolumeExpansion_OFFLINE),
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			id, err := NewIdentity(loadConfig(t, tc.yaml), tc.opts)
			if err != nil {
				t.Fatal(err)
			}
			got, err := id.GetPluginCapabilities(context.Background(), &csi.GetPluginCapabilitiesRequest{})
			if err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(tc.want, got.GetCapabilities(), protocmp.Transform()); diff != "" {
				t.Errorf("GetPluginCapabilities() (-want +got):\n%s", diff)
			}
		})
	}
}

func TestNewIdentityInvalid(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		wantAll []string
	}{
		{"invalid entry", "[BOGUS]", []string{"service.identity.capabilities.service", "BOGUS"}},
		{"non-list value", "CONTROLLER_SERVICE", []string{"service.identity.capabilities.service", "CONTROLLER_SERVICE"}},
		{"non-string entry", "[1]", []string{"service.identity.capabilities.service", "1"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := loadConfig(t, "driver: nfs-client\nservice:\n  identity:\n    capabilities:\n      service: "+tc.value+"\n")
			_, err := NewIdentity(cfg, IdentityOptions{})
			if err == nil {
				t.Fatal("NewIdentity() error = nil, want error")
			}
			for _, s := range tc.wantAll {
				if !strings.Contains(err.Error(), s) {
					t.Errorf("NewIdentity() error = %q, want it to contain %q", err, s)
				}
			}
		})
	}
}

func TestProbeReady(t *testing.T) {
	id, err := NewIdentity(loadConfig(t, "driver: nfs-client\n"), IdentityOptions{})
	if err != nil {
		t.Fatal(err)
	}
	got, err := id.Probe(context.Background(), &csi.ProbeRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if !got.GetReady().GetValue() {
		t.Errorf("Probe().Ready = %v, want true", got.GetReady())
	}
}
