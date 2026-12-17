package node

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"

	"github.com/container-storage-interface/spec/lib/go/csi"

	"github.com/Supporterino/tarn/internal/driver/base"
)

// Options configures [New].
type Options struct {
	// Base supplies identity, capabilities, config and volume context lookup. Required.
	Base *base.Base
	// Mounter and Filesystem run the host tools. Required.
	Mounter    Mounter
	Filesystem Filesystem
	// Attachers serve the node_attach_driver values; at least one, names unique.
	Attachers []Attacher
	// AssertCapabilities is the driver's capability check. Required.
	AssertCapabilities func(caps []*csi.VolumeCapability, nodeAttachDriver string) (bool, string)
	// Detachers are the block detach hooks keyed by lsblk transport; may be empty.
	Detachers map[string]BlockDetacher
	// NamespaceRescanner is the NVMe rescan hook; may be nil.
	NamespaceRescanner NamespaceRescanner
	// Logger receives the service's log lines; nil discards.
	Logger *slog.Logger
}

// Service is the CSI Node service of the POSIX drivers. It is immutable after [New] and safe for
// concurrent use as long as its dependencies are. Node RPCs not implemented here return
// codes.Unimplemented.
//
// Ported from src/driver/index.js (CsiBaseDriver node methods).
type Service struct {
	csi.UnimplementedNodeServer

	base      *base.Base
	mounter   Mounter
	fs        Filesystem
	attachers map[string]Attacher
	assert    func(caps []*csi.VolumeCapability, nodeAttachDriver string) (bool, string)
	detachers map[string]BlockDetacher // may be empty
	rescanner NamespaceRescanner       // may be nil
	logger    *slog.Logger             // never nil
}

var _ csi.NodeServer = (*Service)(nil)

// New validates o and returns the Service. A missing dependency, no attachers or two attachers
// with one name is an error naming the culprit.
func New(o Options) (*Service, error) {
	switch {
	case o.Base == nil:
		return nil, errors.New("node: Base is required")
	case o.Mounter == nil:
		return nil, errors.New("node: Mounter is required")
	case o.Filesystem == nil:
		return nil, errors.New("node: Filesystem is required")
	case o.AssertCapabilities == nil:
		return nil, errors.New("node: AssertCapabilities is required")
	case len(o.Attachers) == 0:
		return nil, errors.New("node: at least one attacher is required")
	}
	attachers := make(map[string]Attacher, len(o.Attachers))
	for _, a := range o.Attachers {
		if a == nil {
			return nil, errors.New("node: nil attacher")
		}
		name := a.Name()
		if _, dup := attachers[name]; dup {
			return nil, fmt.Errorf("node: duplicate attacher %q", name)
		}
		attachers[name] = a
	}
	logger := o.Logger
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return &Service{
		base:      o.Base,
		mounter:   o.Mounter,
		fs:        o.Filesystem,
		attachers: attachers,
		assert:    o.AssertCapabilities,
		detachers: maps.Clone(o.Detachers),
		rescanner: o.NamespaceRescanner,
		logger:    logger,
	}, nil
}

// attacher returns the attacher registered for a node_attach_driver value.
func (s *Service) attacher(name string) (Attacher, bool) {
	a, ok := s.attachers[name]
	return a, ok
}

// blockPath is the file a block volume is bind mounted to inside a staging or target directory.
// Plain concatenation, as upstream.
func blockPath(p string) string { return p + "/block_device" }

// NodeGetCapabilities returns what [base.Base] advertises.
func (s *Service) NodeGetCapabilities(ctx context.Context, req *csi.NodeGetCapabilitiesRequest) (*csi.NodeGetCapabilitiesResponse, error) {
	return s.base.NodeGetCapabilities(ctx, req)
}

// NodeGetInfo returns what [base.Base] reports.
func (s *Service) NodeGetInfo(ctx context.Context, req *csi.NodeGetInfoRequest) (*csi.NodeGetInfoResponse, error) {
	return s.base.NodeGetInfo(ctx, req)
}
