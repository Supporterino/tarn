package node

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/Supporterino/tarn/internal/iscsi"
)

const (
	iscsiSettle          = 2 * time.Second
	iscsiDeviceWait      = 30 * time.Second
	iscsiNodeDBPrefix    = "node-db."
	iscsiNodeDBAttempts  = 5
	iscsiLoginAttempts   = 15
	iscsiAttemptInterval = 2 * time.Second
)

// ISCSIClient is the part of *iscsi.Client the node service uses.
type ISCSIClient interface {
	CreateNodeDBEntry(ctx context.Context, iqn, portal string, attrs []iscsi.Attribute) error
	Login(ctx context.Context, iqn, portal string) error
	GetSession(ctx context.Context, iqn, portal string) (iscsi.Session, bool, error)
	RescanSession(ctx context.Context, id int) error
	DevicePathByPortalIQNLUN(ctx context.Context, portal, iqn, lun string, lookup bool) (string, error)
	GetSessionsDetails(ctx context.Context) ([]iscsi.SessionDetails, error)
	Logout(ctx context.Context, iqn string, portals []string) error
	DeleteNodeDBEntry(ctx context.Context, iqn, portal string) error
}

var _ ISCSIClient = (*iscsi.Client)(nil)

// ISCSIOptions configures [NewISCSIAttacher] and the iscsi detacher.
type ISCSIOptions struct {
	// Client runs iscsiadm. Required.
	Client ISCSIClient
	// Filesystem checks and resolves device paths. Required.
	Filesystem Filesystem
	// Mounter answers mount questions. Required by the detacher; the attacher ignores it.
	Mounter Mounter
	// Logger receives the attach progress lines; nil discards them.
	Logger *slog.Logger
}

// iscsiAttacher serves node_attach_driver "iscsi".
type iscsiAttacher struct {
	client ISCSIClient
	fs     Filesystem
	log    *slog.Logger
}

// NewISCSIAttacher returns the attacher for node_attach_driver "iscsi".
func NewISCSIAttacher(o ISCSIOptions) (Attacher, error) {
	switch {
	case o.Client == nil:
		return nil, errors.New("node: iscsi attacher: Client is required")
	case o.Filesystem == nil:
		return nil, errors.New("node: iscsi attacher: Filesystem is required")
	}
	log := o.Logger
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &iscsiAttacher{client: o.Client, fs: o.Filesystem, log: log}, nil
}

// Name returns "iscsi".
func (*iscsiAttacher) Name() string { return "iscsi" }

// iscsiPortals returns the portals of a volume context: portal, then portals, each trimmed, with
// the default port added and duplicates removed. Upstream tests the raw value for truthiness
// before trimming, so an all-space portal becomes ":3260".
func iscsiPortals(vc map[string]string) []string {
	var portals []string
	if vc["portal"] != "" {
		portals = append(portals, strings.TrimSpace(vc["portal"]))
	}
	if vc["portals"] != "" {
		for _, p := range strings.Split(vc["portals"], ",") {
			portals = append(portals, strings.TrimSpace(p))
		}
	}
	var out []string
	for _, p := range portals {
		if !strings.Contains(p, ":") {
			p += ":3260"
		}
		if !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	return out
}

// iscsiNodeDB returns the node database attributes: node.startup=manual first, then the
// node-db.* secrets in key order. A secret for node.startup replaces the first value.
func iscsiNodeDB(secrets map[string]string) []iscsi.Attribute {
	attrs := []iscsi.Attribute{{Name: "node.startup", Value: "manual"}}
	keys := make([]string, 0, len(secrets))
	for k := range secrets {
		if strings.HasPrefix(k, iscsiNodeDBPrefix) {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	for _, k := range keys {
		name := strings.TrimPrefix(k, iscsiNodeDBPrefix)
		if name == "node.startup" {
			attrs[0].Value = secrets[k]
			continue
		}
		attrs = append(attrs, iscsi.Attribute{Name: name, Value: secrets[k]})
	}
	return attrs
}

// Stage logs in to every portal, waits for the LUN's device and returns the block device to
// mount: the multipath device when there is more than one portal or a device is already a
// device-mapper slave, else the single device.
//
// Ported from src/driver/index.js NodeStageVolume (880-1075).
func (a *iscsiAttacher) Stage(ctx context.Context, req *StageRequest) (StageResult, error) {
	iqn, lun := req.VolumeContext["iqn"], req.VolumeContext["lun"]
	portals := iscsiPortals(req.VolumeContext)
	attrs := iscsiNodeDB(req.Secrets)

	var devices []string
	for _, p := range portals {
		dev, err := a.attachPortal(ctx, iqn, lun, p, attrs)
		if err != nil {
			return StageResult{}, err
		}
		if dev != "" && !slices.Contains(devices, dev) {
			devices = append(devices, dev)
		}
	}

	// let things settle; this helps in dm scenarios
	if err := sleepCtx(ctx, iscsiSettle); err != nil {
		return StageResult{}, fmt.Errorf("wait for device mapper: %w", err)
	}
	if len(devices) == 0 {
		return StageResult{}, status.Error(codes.Unknown, "unable to attach any iscsi devices")
	}
	if len(devices) != len(portals) {
		a.log.Warn("failed to attach all iscsi devices/targets/portals")
	}

	slaves, err := a.fs.GetAllDeviceMapperSlaveDevices(ctx)
	if err != nil {
		return StageResult{}, err
	}
	device := devices[0]
	if len(portals) > 1 || slices.ContainsFunc(devices, func(d string) bool { return slices.Contains(slaves, d) }) {
		device, err = a.fs.GetDeviceMapperDeviceFromSlaves(ctx, devices, false)
		if err != nil {
			return StageResult{}, err
		}
		if device == "" {
			return StageResult{}, status.Error(codes.Unknown, "failed to discover multipath device")
		}
	}
	return StageResult{Device: device, BlockDevice: true}, nil
}

// attachPortal creates the node entry, logs in and waits for the LUN device at one portal. It
// returns the device's real path, or "" when the device did not appear in time.
func (a *iscsiAttacher) attachPortal(ctx context.Context, iqn, lun, portal string, attrs []iscsi.Attribute) (string, error) {
	if err := retryDelay(ctx, iscsiNodeDBAttempts, iscsiAttemptInterval, func() error {
		return a.client.CreateNodeDBEntry(ctx, iqn, portal, attrs)
	}); err != nil {
		return "", err
	}
	if err := retryDelay(ctx, iscsiLoginAttempts, iscsiAttemptInterval, func() error {
		return a.client.Login(ctx, iqn, portal)
	}); err != nil {
		return "", err
	}

	sess, ok, err := a.client.GetSession(ctx, iqn, portal)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", status.Error(codes.Unknown, fmt.Sprintf("unable to find iscsi session for iqn: %s, portal: %s", iqn, portal))
	}
	sp, err := iscsi.ParsePortal(sess.Portal)
	if err != nil {
		return "", err
	}
	// rescan in scenarios when login previously occurred but volumes never appeared
	if err := a.client.RescanSession(ctx, sess.ID); err != nil {
		return "", err
	}
	dev, err := a.client.DevicePathByPortalIQNLUN(ctx, fmt.Sprintf("%s:%d", sp.Host, sp.Port), iqn, lun, false)
	if err != nil {
		return "", err
	}

	found, err := a.waitForDevice(ctx, dev)
	if err != nil || !found {
		return "", err
	}
	resolved, err := a.fs.Realpath(ctx, dev)
	if err != nil {
		return "", err
	}
	a.log.Info(fmt.Sprintf("successfully logged into portal %s and created device %s with realpath %s", portal, dev, resolved))
	return resolved, nil
}

// waitForDevice polls for dev every 2 s and gives up with a warning once more than 30 s have
// passed since the first check.
func (a *iscsiAttacher) waitForDevice(ctx context.Context, dev string) (bool, error) {
	start := time.Now()
	ok, err := a.fs.PathExists(dev)
	for !ok && err == nil {
		if err = sleepCtx(ctx, iscsiAttemptInterval); err != nil {
			return false, fmt.Errorf("wait for device %s: %w", dev, err)
		}
		if ok, err = a.fs.PathExists(dev); ok || err != nil {
			break
		}
		if time.Since(start) > iscsiDeviceWait {
			a.log.Warn("hit timeout waiting for device node to appear: " + dev)
			break
		}
	}
	return ok, err
}
