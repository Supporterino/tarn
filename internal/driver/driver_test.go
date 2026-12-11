package driver_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/container-storage-interface/spec/lib/go/csi"

	"github.com/Supporterino/tarn/internal/config"
	"github.com/Supporterino/tarn/internal/driver"
	"github.com/Supporterino/tarn/internal/driver/base"
	"github.com/Supporterino/tarn/internal/kube"
	"github.com/Supporterino/tarn/internal/tmpl"
)

type testDriver struct{}

func (testDriver) Identity() csi.IdentityServer {
	return csi.UnimplementedIdentityServer{}
}
func (testDriver) Controller() csi.ControllerServer { return nil }
func (testDriver) Node() csi.NodeServer             { return nil }

// Test driver satisfies the interface.
var _ driver.Driver = testDriver{}

func loadConfig(t *testing.T, name string) *config.Config {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("driver: \""+name+"\"\n"), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	cfg, err := config.Load(path, func(string) string { return "" })
	if err != nil {
		t.Fatalf("config.Load(driver %q): %v", name, err)
	}
	return cfg
}

// Ported from src/driver/factory.js factory: all 34 names are recognised.
func TestNewAllNamesRecognised(t *testing.T) {
	names := driver.Names()
	if len(names) != 34 {
		t.Fatalf("Names() has %d entries, want 34", len(names))
	}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			d, err := driver.New(context.Background(), driver.Deps{}, loadConfig(t, name))
			if d != nil {
				t.Errorf("New(%q) driver = %v, want nil", name, d)
			}
			want := "driver " + name + " is not implemented in this build"
			if err == nil || err.Error() != want {
				t.Errorf("New(%q) error = %v, want %q", name, err, want)
			}
		})
	}
}

// Ported from src/driver/factory.js factory: unknown name rejected.
func TestNewUnknownNameRejected(t *testing.T) {
	for _, name := range []string{"nfs", "Local-Hostpath", ""} {
		t.Run("name="+name, func(t *testing.T) {
			d, err := driver.New(context.Background(), driver.Deps{}, loadConfig(t, name))
			if d != nil {
				t.Errorf("New(%q) driver = %v, want nil", name, d)
			}
			want := "invalid csi driver: " + name
			if err == nil || err.Error() != want {
				t.Errorf("New(%q) error = %v, want %q", name, err, want)
			}
		})
	}
}

func TestNamesReturnsFreshSlice(t *testing.T) {
	first := driver.Names()
	first[0] = "changed"

	second := driver.Names()
	if len(second) != 34 {
		t.Fatalf("Names() length = %d, want 34", len(second))
	}
	if second[0] != "freenas-nfs" {
		t.Errorf("Names()[0] = %q, want freenas-nfs", second[0])
	}
	seen := map[string]bool{}
	for _, n := range second {
		if seen[n] {
			t.Errorf("Names() has duplicate %q", n)
		}
		seen[n] = true
	}
}

// Ported from src/driver/factory.js factory: order of the switch cases.
func TestNamesOrder(t *testing.T) {
	names := driver.Names()
	tail := []string{
		"zfs-local-ephemeral-inline", "smb-client", "nfs-client", "local-hostpath",
		"lustre-client", "objectivefs", "containerd-oci-ephemeral-inline",
		"vhd-ephemeral-inline", "node-manual",
	}
	if got := names[len(names)-len(tail):]; !slices.Equal(got, tail) {
		t.Errorf("Names() tail = %v, want %v", got, tail)
	}
}

func TestUpstreamClass(t *testing.T) {
	tests := []struct {
		name, class string
		ok          bool
	}{
		{"truenas-iscsi", "FreeNASSshDriver", true},
		{"truenas-api-iscsi", "FreeNASApiDriver", true},
		{"synology-nfs", "ControllerSynologyDriver", true},
		{"zfs-generic-nfs", "ControllerZfsGenericDriver", true},
		{"zfs-local-zvol", "ControllerZfsLocalDriver", true},
		{"zfs-local-ephemeral-inline", "ZfsLocalEphemeralInlineDriver", true},
		{"smb-client", "ControllerSmbClientDriver", true},
		{"nfs-client", "ControllerNfsClientDriver", true},
		{"local-hostpath", "ControllerLocalHostpathDriver", true},
		{"lustre-client", "ControllerLustreClientDriver", true},
		{"objectivefs", "ControllerObjectiveFSDriver", true},
		{"containerd-oci-ephemeral-inline", "EphemeralInlineContainerDOciDriver", true},
		{"vhd-ephemeral-inline", "EphemeralInlineVHDDriver", true},
		{"node-manual", "NodeManualDriver", true},
		{"nfs", "", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			class, ok := driver.UpstreamClass(tc.name)
			if class != tc.class || ok != tc.ok {
				t.Errorf("UpstreamClass(%q) = (%q, %v), want (%q, %v)", tc.name, class, ok, tc.class, tc.ok)
			}
		})
	}
}

// scenario: Zero Deps still accepted
func TestNewZeroDepsNoPanic(t *testing.T) {
	_, err := driver.New(context.Background(), driver.Deps{}, loadConfig(t, "nfs-client"))
	want := "driver nfs-client is not implemented in this build"
	if err == nil || err.Error() != want {
		t.Errorf("New(zero Deps, nfs-client) error = %v, want %q", err, want)
	}
}

// Deps carries the shared dependencies; populated values are accepted by New.
func TestNewPopulatedDeps(t *testing.T) {
	lookup := func(string) (string, bool) { return "", false }
	deps := driver.Deps{
		Cache:         driver.NewCache(),
		LookupEnv:     lookup,
		Kube:          kube.New(nil),
		Templates:     tmpl.NewRenderer(),
		VolumeContext: base.NewVolumeContextCache(lookup, nil),
	}
	_, err := driver.New(context.Background(), deps, loadConfig(t, "nfs-client"))
	if err == nil {
		t.Error("New(populated Deps, nfs-client) error = nil, want not implemented")
	}
}
