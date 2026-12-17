package base

import (
	"context"
	"fmt"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"google.golang.org/protobuf/types/known/wrapperspb"

	"github.com/Supporterino/tarn/internal/config"
)

const (
	serviceKey         = "service.identity.capabilities.service"
	volumeExpansionKey = "service.identity.capabilities.volume_expansion"
)

// IdentityOptions configures [NewIdentity].
type IdentityOptions struct {
	Name, Version          string   // --csi-name and the Tarn version (no "v")
	DefaultService         []string // used when the config has no service list; nil: ["CONTROLLER_SERVICE"]
	DefaultVolumeExpansion []string // used when the config has no volume_expansion list; nil: ["ONLINE"]
}

// Identity is the CSI Identity service shared by every driver. It is immutable after
// [NewIdentity] and safe for concurrent use.
type Identity struct {
	csi.UnimplementedIdentityServer
	name, version   string
	service         []csi.PluginCapability_Service_Type
	volumeExpansion []csi.PluginCapability_VolumeExpansion_Type
}

var _ csi.IdentityServer = (*Identity)(nil)

// NewIdentity builds the Identity service, reading the advertised capabilities from
// service.identity.capabilities in cfg. A missing or null list falls back to the defaults in o;
// an empty list advertises nothing of that kind. Unknown capability names are an error.
func NewIdentity(cfg *config.Config, o IdentityOptions) (*Identity, error) {
	defService := o.DefaultService
	if defService == nil {
		defService = []string{"CONTROLLER_SERVICE"}
	}
	defExpansion := o.DefaultVolumeExpansion
	if defExpansion == nil {
		defExpansion = []string{"ONLINE"}
	}
	svc, err := capabilityValues(cfg, serviceKey, defService, csi.PluginCapability_Service_Type_value)
	if err != nil {
		return nil, err
	}
	exp, err := capabilityValues(cfg, volumeExpansionKey, defExpansion, csi.PluginCapability_VolumeExpansion_Type_value)
	if err != nil {
		return nil, err
	}
	i := &Identity{name: o.Name, version: o.Version}
	for _, v := range svc {
		i.service = append(i.service, csi.PluginCapability_Service_Type(v))
	}
	for _, v := range exp {
		i.volumeExpansion = append(i.volumeExpansion, csi.PluginCapability_VolumeExpansion_Type(v))
	}
	return i, nil
}

// capabilityValues reads the string list at key (or def when missing or null) and maps each
// entry through enum.
func capabilityValues(cfg *config.Config, key string, def []string, enum map[string]int32) ([]int32, error) {
	names, err := capabilityNames(cfg, key, def)
	if err != nil {
		return nil, err
	}
	return capabilityValuesFromNames(names, key, enum)
}

// capabilityNames returns the list configured at key, or def when the key is absent or null.
func capabilityNames(cfg *config.Config, key string, def []string) ([]string, error) {
	v, ok := cfg.Get(key)
	if !ok || v == nil {
		return def, nil
	}
	list, ok := v.([]any)
	if !ok {
		return nil, fmt.Errorf("invalid value %v in %s: want a list", v, key)
	}
	names := make([]string, 0, len(list))
	for _, e := range list {
		s, ok := e.(string)
		if !ok {
			return nil, fmt.Errorf("invalid value %v in %s: want a string", e, key)
		}
		names = append(names, s)
	}
	return names, nil
}

// GetPluginInfo returns the plugin name and version.
//
// Ported from src/driver/index.js GetPluginInfo; vendor_version is Tarn's version and the
// manifest identifies the port (docs/compatibility.md, Intentional differences).
func (i *Identity) GetPluginInfo(_ context.Context, _ *csi.GetPluginInfoRequest) (*csi.GetPluginInfoResponse, error) {
	return &csi.GetPluginInfoResponse{
		Name:          i.name,
		VendorVersion: i.version,
		Manifest:      map[string]string{"product": "tarn", "compatible_with": "democratic-csi 1.9.5"},
	}, nil
}

// GetPluginCapabilities returns the configured service capabilities followed by the volume
// expansion capabilities.
//
// Ported from src/driver/index.js GetPluginCapabilities. The defaults differ from upstream's
// ["UNKNOWN"]; drivers pass their own through [IdentityOptions].
func (i *Identity) GetPluginCapabilities(_ context.Context, _ *csi.GetPluginCapabilitiesRequest) (*csi.GetPluginCapabilitiesResponse, error) {
	resp := &csi.GetPluginCapabilitiesResponse{}
	for _, t := range i.service {
		resp.Capabilities = append(resp.Capabilities, &csi.PluginCapability{
			Type: &csi.PluginCapability_Service_{Service: &csi.PluginCapability_Service{Type: t}},
		})
	}
	for _, t := range i.volumeExpansion {
		resp.Capabilities = append(resp.Capabilities, &csi.PluginCapability{
			Type: &csi.PluginCapability_VolumeExpansion_{VolumeExpansion: &csi.PluginCapability_VolumeExpansion{Type: t}},
		})
	}
	return resp, nil
}

// Probe reports the plugin as ready.
//
// Ported from src/driver/index.js Probe.
func (i *Identity) Probe(_ context.Context, _ *csi.ProbeRequest) (*csi.ProbeResponse, error) {
	return &csi.ProbeResponse{Ready: wrapperspb.Bool(true)}, nil
}
