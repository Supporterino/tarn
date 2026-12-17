package base

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"

	"github.com/Masterminds/semver/v3"
	"github.com/container-storage-interface/spec/lib/go/csi"
	corev1 "k8s.io/api/core/v1"

	"github.com/Supporterino/tarn/internal/config"
	"github.com/Supporterino/tarn/internal/tmpl"
)

const accessModesKey = "csi.access_modes"

// PVFinder finds the PersistentVolume of a volume handle; implemented by internal/kube.
type PVFinder interface {
	FindPVByVolumeHandle(ctx context.Context, driverName, handle string) (*corev1.PersistentVolume, error)
}

// VolumeContextSource returns the cached volume_context of a volume id.
type VolumeContextSource interface {
	Get(volumeID string) (map[string]string, bool)
}

// Options configures [New].
type Options struct {
	Identity           IdentityOptions
	CSIVersion         *semver.Version // --csi-version; gates the default capabilities
	CSIName            string
	ControllerDefaults GatedCapabilities
	NodeDefaults       GatedCapabilities
	LookupEnv          func(string) (string, bool) // nil: nothing is set
	Hostname           func() (string, error)      // nil: os.Hostname
	Logger             *slog.Logger                // nil: discard
	Renderer           *tmpl.Renderer
	PVFinder           PVFinder
	VolumeContext      VolumeContextSource
}

// Base is what every driver inherits from upstream's CsiBaseDriver. Drivers embed *Base. It is
// immutable after [New] and safe for concurrent use.
type Base struct {
	*Identity

	cfg            *config.Config
	csiVersion     *semver.Version
	csiName        string
	lookupEnv      func(string) (string, bool)
	hostname       func() (string, error)
	logger         *slog.Logger
	renderer       *tmpl.Renderer
	pvFinder       PVFinder
	volumeContext  VolumeContextSource
	controllerCaps []csi.ControllerServiceCapability_RPC_Type
	nodeCaps       []csi.NodeServiceCapability_RPC_Type
	accessModes    []string
	accessModesSet bool // csi.access_modes is configured
}

// New builds a Base: the Identity service, the controller and node capability lists (validated
// once) and the optional csi.access_modes restriction.
//
// Ported from src/driver/index.js constructor.
func New(cfg *config.Config, o Options) (*Base, error) {
	id, err := NewIdentity(cfg, o.Identity)
	if err != nil {
		return nil, err
	}
	b := &Base{
		Identity:      id,
		cfg:           cfg,
		csiVersion:    o.CSIVersion,
		csiName:       o.CSIName,
		lookupEnv:     o.LookupEnv,
		hostname:      o.Hostname,
		logger:        o.Logger,
		renderer:      o.Renderer,
		pvFinder:      o.PVFinder,
		volumeContext: o.VolumeContext,
	}
	if b.lookupEnv == nil {
		b.lookupEnv = func(string) (string, bool) { return "", false }
	}
	if b.hostname == nil {
		b.hostname = os.Hostname
	}
	if b.logger == nil {
		b.logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	cc, err := rpcValues(cfg, b.logger, controllerRPCKey, o.ControllerDefaults, o.CSIVersion, csi.ControllerServiceCapability_RPC_Type_value)
	if err != nil {
		return nil, err
	}
	for _, v := range cc {
		b.controllerCaps = append(b.controllerCaps, csi.ControllerServiceCapability_RPC_Type(v))
	}
	nc, err := rpcValues(cfg, b.logger, nodeRPCKey, o.NodeDefaults, o.CSIVersion, csi.NodeServiceCapability_RPC_Type_value)
	if err != nil {
		return nil, err
	}
	for _, v := range nc {
		b.nodeCaps = append(b.nodeCaps, csi.NodeServiceCapability_RPC_Type(v))
	}
	if v, ok := cfg.Get(accessModesKey); ok && v != nil {
		list, ok := v.([]any)
		if !ok {
			return nil, fmt.Errorf("invalid value %v in %s: want a list", v, accessModesKey)
		}
		for _, e := range list {
			s, ok := e.(string)
			if !ok {
				return nil, fmt.Errorf("invalid value %v in %s: want a string", e, accessModesKey)
			}
			b.accessModes = append(b.accessModes, s)
		}
		b.accessModesSet = true
	}
	return b, nil
}
