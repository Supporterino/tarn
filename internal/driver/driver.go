package driver

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/container-storage-interface/spec/lib/go/csi"
	lru "github.com/hashicorp/golang-lru/v2"

	"github.com/Supporterino/tarn/internal/cli"
	"github.com/Supporterino/tarn/internal/config"
	"github.com/Supporterino/tarn/internal/driver/base"
	"github.com/Supporterino/tarn/internal/kube"
	"github.com/Supporterino/tarn/internal/tmpl"
)

// Driver is one configured storage backend. Identity is always present; Controller and Node
// return nil when the driver has no such service.
type Driver interface {
	Identity() csi.IdentityServer
	Controller() csi.ControllerServer // nil: the driver has no controller service
	Node() csi.NodeServer             // nil: the driver has no node service
}

// Deps are the process-wide dependencies passed to every driver constructor.
type Deps struct {
	Logger        *slog.Logger
	Options       *cli.Options
	Cache         *lru.Cache[string, any]     // NewCache(); upstream's process-wide lru-cache (max 500)
	LookupEnv     func(string) (string, bool) // environment, built from environ in cmd/tarn
	Kube          *kube.Client                // lazy; nothing connects until first use
	Templates     *tmpl.Renderer
	VolumeContext *base.VolumeContextCache
}

// entry pairs a driver name with the upstream class that implements it.
type entry struct{ name, class string }

// table returns the driver names in src/driver/factory.js order with their upstream classes.
// It returns a fresh slice on every call so callers cannot corrupt shared state.
func table() []entry {
	const (
		freenasSSH = "FreeNASSshDriver"
		freenasAPI = "FreeNASApiDriver"
		synology   = "ControllerSynologyDriver"
		zfsGeneric = "ControllerZfsGenericDriver"
		zfsLocal   = "ControllerZfsLocalDriver"
	)
	return []entry{
		{"freenas-nfs", freenasSSH},
		{"freenas-smb", freenasSSH},
		{"freenas-iscsi", freenasSSH},
		{"freenas-nvmeof", freenasSSH},
		{"truenas-nfs", freenasSSH},
		{"truenas-smb", freenasSSH},
		{"truenas-iscsi", freenasSSH},
		{"truenas-nvmeof", freenasSSH},
		{"freenas-api-nfs", freenasAPI},
		{"freenas-api-smb", freenasAPI},
		{"freenas-api-iscsi", freenasAPI},
		{"freenas-api-nvmeof", freenasAPI},
		{"truenas-api-nfs", freenasAPI},
		{"truenas-api-smb", freenasAPI},
		{"truenas-api-iscsi", freenasAPI},
		{"truenas-api-nvmeof", freenasAPI},
		{"synology-nfs", synology},
		{"synology-smb", synology},
		{"synology-iscsi", synology},
		{"zfs-generic-nfs", zfsGeneric},
		{"zfs-generic-smb", zfsGeneric},
		{"zfs-generic-iscsi", zfsGeneric},
		{"zfs-generic-nvmeof", zfsGeneric},
		{"zfs-local-dataset", zfsLocal},
		{"zfs-local-zvol", zfsLocal},
		{"zfs-local-ephemeral-inline", "ZfsLocalEphemeralInlineDriver"},
		{"smb-client", "ControllerSmbClientDriver"},
		{"nfs-client", "ControllerNfsClientDriver"},
		{"local-hostpath", "ControllerLocalHostpathDriver"},
		{"lustre-client", "ControllerLustreClientDriver"},
		{"objectivefs", "ControllerObjectiveFSDriver"},
		{"containerd-oci-ephemeral-inline", "EphemeralInlineContainerDOciDriver"},
		{"vhd-ephemeral-inline", "EphemeralInlineVHDDriver"},
		{"node-manual", "NodeManualDriver"},
	}
}

// New builds the driver selected by cfg.Driver(), like src/driver/factory.js factory.
// An unknown name fails with "invalid csi driver: <name>"; a known name whose implementation
// has not landed yet fails with "driver <name> is not implemented in this build".
func New(_ context.Context, _ Deps, cfg *config.Config) (Driver, error) {
	name := cfg.Driver()
	if _, ok := UpstreamClass(name); !ok {
		return nil, fmt.Errorf("invalid csi driver: %s", name)
	}
	return nil, fmt.Errorf("driver %s is not implemented in this build", name)
}

// Names returns the 34 driver names accepted by [New], in src/driver/factory.js order.
// The caller owns the returned slice.
func Names() []string {
	t := table()
	names := make([]string, len(t))
	for i, e := range t {
		names[i] = e.name
	}
	return names
}

// UpstreamClass returns the democratic-csi class that implements the named driver, and
// whether the name is known.
func UpstreamClass(name string) (string, bool) {
	for _, e := range table() {
		if e.name == name {
			return e.class, true
		}
	}
	return "", false
}
