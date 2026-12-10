package sanity_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/container-storage-interface/spec/lib/go/csi"
	csisanity "github.com/kubernetes-csi/csi-test/v5/pkg/sanity"

	"github.com/Supporterino/tarn/internal/config"
	"github.com/Supporterino/tarn/internal/driver/base"
	"github.com/Supporterino/tarn/test/sanity"
)

// identityOnly is a driver.Driver with an Identity service and nothing else.
type identityOnly struct{ id csi.IdentityServer }

func (d identityOnly) Identity() csi.IdentityServer   { return d.id }
func (identityOnly) Controller() csi.ControllerServer { return nil }
func (identityOnly) Node() csi.NodeServer             { return nil }

// TestIdentityOnly covers the sanity-harness scenarios "Identity specs pass", "Cleanup" and
// "Controller and Node specs skipped": with focus "Identity Service" a Controller or Node spec
// would fail with an unknown service, so a passing run proves they were skipped.
func TestIdentityOnly(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("driver: local-hostpath\n"), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	cfg, err := config.Load(path, func(string) string { return "" })
	if err != nil {
		t.Fatalf("config.Load(%q) = %v", path, err)
	}
	id, err := base.NewIdentity(cfg, base.IdentityOptions{Name: "org.tarn.sanity", Version: "0.0.0-test"})
	if err != nil {
		t.Fatalf("base.NewIdentity() = %v", err)
	}

	var address string
	// A subtest, so the harness cleanup has run when it returns and the directory can be checked.
	t.Run("run", func(t *testing.T) {
		sanity.Run(t, identityOnly{id}, sanity.Options{
			Focus:     "Identity Service",
			Configure: func(c *csisanity.TestConfig) { address = c.Address },
		})
	})

	sock := strings.TrimPrefix(address, "unix://")
	if sock == "" {
		t.Fatal("Configure was not called")
	}
	if _, err := os.Stat(filepath.Dir(sock)); !os.IsNotExist(err) {
		t.Errorf("temp dir %q after Run: stat err = %v, want not exist", filepath.Dir(sock), err)
	}
}
