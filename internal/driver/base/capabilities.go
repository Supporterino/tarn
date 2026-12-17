package base

import (
	"context"
	"fmt"
	"log/slog"
	"slices"

	"github.com/Masterminds/semver/v3"
	"github.com/container-storage-interface/spec/lib/go/csi"

	"github.com/Supporterino/tarn/internal/config"
)

const (
	controllerRPCKey = "service.controller.capabilities.rpc"
	nodeRPCKey       = "service.node.capabilities.rpc"

	// removedCapability is accepted in the rpc lists but dropped: CSI spec v1.14.0 has no
	// VOLUME_CONDITION capability.
	removedCapability = "VOLUME_CONDITION"
)

// Gate adds capability names when the CSI version satisfies Constraint.
type Gate struct {
	Constraint string // semver constraint such as ">=1.3.0"
	Add        []string
}

// GatedCapabilities is a driver's default capability list: names that are always advertised
// plus names added by CSI version, like upstream's `semver.satisfies(csiVersion, ...)` pushes.
type GatedCapabilities struct {
	Always []string
	Gates  []Gate
}

// Resolve returns Always followed by the Add list of every gate, in declaration order, whose
// constraint v satisfies. A constraint that does not parse is an error.
//
// Ported from the rpc default blocks in src/driver/controller-zfs/index.js constructor.
func (g GatedCapabilities) Resolve(v *semver.Version) ([]string, error) {
	out := append([]string(nil), g.Always...)
	for _, gate := range g.Gates {
		c, err := semver.NewConstraint(gate.Constraint)
		if err != nil {
			return nil, fmt.Errorf("invalid capability gate constraint %q: %w", gate.Constraint, err)
		}
		if v != nil && c.Check(v) {
			out = append(out, gate.Add...)
		}
	}
	return out, nil
}

// rpcValues resolves the capability names at key. Unlike [capabilityValues] (used by Identity),
// a key that is present but null yields ["UNKNOWN"], as upstream's `rpc || ["UNKNOWN"]` does;
// a missing key yields the gated defaults.
func rpcValues(cfg *config.Config, logger *slog.Logger, key string, def GatedCapabilities, v *semver.Version, enum map[string]int32) ([]int32, error) {
	val, ok := cfg.Get(key)
	if ok && val == nil {
		return capabilityValuesFromNames([]string{"UNKNOWN"}, key, enum)
	}
	if !ok {
		names, err := def.Resolve(v)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", key, err)
		}
		return capabilityValuesFromNames(names, key, enum)
	}
	names, err := capabilityNames(cfg, key, nil)
	if err != nil {
		return nil, err
	}
	if slices.Contains(names, removedCapability) {
		logger.Warn(removedCapability+" was removed from the CSI spec and is not advertised", "key", key)
		names = slices.DeleteFunc(slices.Clone(names), func(n string) bool { return n == removedCapability })
	}
	return capabilityValuesFromNames(names, key, enum)
}

func capabilityValuesFromNames(names []string, key string, enum map[string]int32) ([]int32, error) {
	out := make([]int32, 0, len(names))
	for _, n := range names {
		v, ok := enum[n]
		if !ok {
			return nil, fmt.Errorf("invalid value %q in %s", n, key)
		}
		out = append(out, v)
	}
	return out, nil
}

// ControllerGetCapabilities returns the configured or default controller RPC capabilities.
//
// Ported from src/driver/index.js ControllerGetCapabilities.
func (b *Base) ControllerGetCapabilities(_ context.Context, _ *csi.ControllerGetCapabilitiesRequest) (*csi.ControllerGetCapabilitiesResponse, error) {
	resp := &csi.ControllerGetCapabilitiesResponse{}
	for _, t := range b.controllerCaps {
		resp.Capabilities = append(resp.Capabilities, &csi.ControllerServiceCapability{
			Type: &csi.ControllerServiceCapability_Rpc{Rpc: &csi.ControllerServiceCapability_RPC{Type: t}},
		})
	}
	return resp, nil
}

// NodeGetCapabilities returns the configured or default node RPC capabilities.
//
// Ported from src/driver/index.js NodeGetCapabilities.
func (b *Base) NodeGetCapabilities(_ context.Context, _ *csi.NodeGetCapabilitiesRequest) (*csi.NodeGetCapabilitiesResponse, error) {
	resp := &csi.NodeGetCapabilitiesResponse{}
	for _, t := range b.nodeCaps {
		resp.Capabilities = append(resp.Capabilities, &csi.NodeServiceCapability{
			Type: &csi.NodeServiceCapability_Rpc{Rpc: &csi.NodeServiceCapability_RPC{Type: t}},
		})
	}
	return resp, nil
}
