package base

import (
	"slices"

	"github.com/Masterminds/semver/v3"
	"github.com/container-storage-interface/spec/lib/go/csi"

	"github.com/Supporterino/tarn/internal/config"
)

// Config returns the loaded driver config. Callers must not modify it.
func (b *Base) Config() *config.Config { return b.cfg }

// CSIVersion returns the --csi-version given in Options, possibly nil.
func (b *Base) CSIVersion() *semver.Version { return b.csiVersion }

// HasNodeCapability reports whether the resolved node RPC capabilities,
// configured or default, contain the enum value named name.
// Ported from the driver.options.service.node.capabilities.rpc.includes(...)
// checks in src/driver/index.js.
func (b *Base) HasNodeCapability(name string) bool {
	v, ok := csi.NodeServiceCapability_RPC_Type_value[name]
	if !ok {
		return false
	}
	return slices.Contains(b.nodeCaps, csi.NodeServiceCapability_RPC_Type(v))
}
