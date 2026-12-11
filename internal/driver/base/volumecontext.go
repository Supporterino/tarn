package base

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"strconv"
	"strings"
	"sync"
)

const (
	volumeContextDriverKey = "_private.csi.volume.volumeContext.driver"
	privateVolumeContext   = "_private.volume_context"
)

// csiSanity reports whether CSI_SANITY loosely equals 1, like JavaScript's `process.env.CSI_SANITY == 1`.
func csiSanity(lookupEnv func(string) (string, bool)) bool {
	if lookupEnv == nil {
		return false
	}
	v, ok := lookupEnv("CSI_SANITY")
	if !ok {
		return false
	}
	f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
	return err == nil && f == 1
}

// VolumeContextCache is the in-memory volume_context cache of the memory volume context driver.
// It only stores anything when CSI_SANITY equals 1. It is safe for concurrent use.
type VolumeContextCache struct {
	mu        sync.Mutex
	m         map[string]map[string]string
	lookupEnv func(string) (string, bool)
	logger    *slog.Logger
}

var _ VolumeContextSource = (*VolumeContextCache)(nil)

// NewVolumeContextCache returns an empty cache. A nil lookupEnv means nothing is set; a nil
// logger discards.
func NewVolumeContextCache(lookupEnv func(string) (string, bool), logger *slog.Logger) *VolumeContextCache {
	if logger == nil {
		logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	return &VolumeContextCache{m: map[string]map[string]string{}, lookupEnv: lookupEnv, logger: logger}
}

// Set remembers a copy of vc for volumeID when CSI_SANITY is 1 and no entry exists yet. It
// always returns nil.
//
// Ported from src/driver/index.js setVolumeContextCache.
func (c *VolumeContextCache) Set(ctx context.Context, volumeID string, vc map[string]string) error {
	if !csiSanity(c.lookupEnv) {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.m[volumeID]; ok {
		return nil
	}
	c.logger.DebugContext(ctx, fmt.Sprintf("setting volume_context_cache %s %s", volumeID, jsonString(vc)))
	c.m[volumeID] = maps.Clone(vc)
	return nil
}

// Get returns a copy of the volume_context of volumeID, or nil, false when there is none. A nil
// cache has none.
func (c *VolumeContextCache) Get(volumeID string) (map[string]string, bool) {
	if c == nil {
		return nil, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	vc, ok := c.m[volumeID]
	if !ok {
		return nil, false
	}
	return maps.Clone(vc), true
}

// jsonString renders v like JavaScript's %j; a nil map is null.
func jsonString(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprintf("%v", v)
	}
	return string(b)
}

// VolumeContextDriver returns which source volume_context is derived from: the configured
// _private.csi.volume.volumeContext.driver, else "kubernetes" inside a cluster, else "memory"
// under csi-sanity, else "".
//
// Ported from src/driver/index.js getDerivedVolumeContextDriver.
func (b *Base) VolumeContextDriver() string {
	if d, ok := b.cfg.GetString(volumeContextDriverKey); ok && d != "" {
		return d
	}
	for _, k := range []string{"KUBERNETES_SERVICE_HOST", "KUBERNETES_SERVICE_PORT"} {
		if v, _ := b.lookupEnv(k); v != "" {
			return "kubernetes"
		}
	}
	if csiSanity(b.lookupEnv) {
		return "memory"
	}
	return ""
}

// DerivedVolumeContext looks up the volume_context of volumeID in the selected volume context
// driver, falling back to _private.volume_context.<volumeID> in the config. It returns nil, nil
// when nothing is found.
//
// Ported from src/driver/index.js getDerivedVolumeContext.
func (b *Base) DerivedVolumeContext(ctx context.Context, volumeID string) (map[string]string, error) {
	d := b.VolumeContextDriver()
	name := d
	if name == "" {
		name = "undefined" // JavaScript interpolates undefined
	}
	b.logger.DebugContext(ctx, "looking up volume_context using driver: "+name)

	var vc map[string]string
	switch d {
	case "memory":
		if b.volumeContext != nil {
			vc, _ = b.volumeContext.Get(volumeID)
		}
	case "kubernetes":
		if b.pvFinder == nil {
			return nil, fmt.Errorf("find pv of volume %q: no pv finder configured", volumeID)
		}
		pv, err := b.pvFinder.FindPVByVolumeHandle(ctx, b.csiName, volumeID)
		if err != nil {
			return nil, fmt.Errorf("find pv of volume %q: %w", volumeID, err)
		}
		if pv != nil && pv.Spec.CSI != nil {
			vc = pv.Spec.CSI.VolumeAttributes
		}
	default:
		return nil, fmt.Errorf("unknow derived volume context driver: %s", name)
	}

	if vc == nil {
		var err error
		if vc, err = b.privateVolumeContext(volumeID); err != nil {
			return nil, err
		}
	}
	b.logger.DebugContext(ctx, "retrived derived volume_context "+jsonString(vc)) //nolint:misspell // upstream wording
	return vc, nil
}

// privateVolumeContext reads _private.volume_context.<volumeID>, converting values like JS String().
func (b *Base) privateVolumeContext(volumeID string) (map[string]string, error) {
	all, _ := b.cfg.Get(privateVolumeContext)
	m, ok := all.(map[string]any)
	if !ok {
		return nil, nil
	}
	raw, ok := m[volumeID].(map[string]any) // not Get: a volume id may contain "." or "["
	if !ok {
		return nil, nil
	}
	vc := make(map[string]string, len(raw))
	for k, v := range raw {
		switch n := v.(type) {
		case string:
			vc[k] = n
		case int64:
			vc[k] = strconv.FormatInt(n, 10)
		case float64:
			vc[k] = strconv.FormatFloat(n, 'f', -1, 64)
		case bool:
			vc[k] = strconv.FormatBool(n)
		case nil:
			vc[k] = "null"
		default:
			return nil, fmt.Errorf("%s.%s.%s: want a scalar value, got %T", privateVolumeContext, volumeID, k, v)
		}
	}
	return vc, nil
}
