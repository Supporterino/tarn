package base

import (
	"strings"

	"github.com/Supporterino/tarn/internal/config"
)

// overlayProps is the allow-list of options a StorageClass overlay may change.
var overlayProps = [...]string{"zfs.zvolBlocksize"}

// MergedOptions returns a copy of the driver config with the allow-listed keys of each overlay
// applied in order, so the last overlay wins. The base config is never modified.
//
// Ported from src/driver/index.js getMergedDriverOptions; upstream's shallow copy leaks the
// overlay into the shared config, this one does not.
func (b *Base) MergedOptions(overlays []map[string]any) *config.Config {
	c := b.cfg.Clone()
	for _, o := range overlays {
		for _, prop := range overlayProps {
			if v, ok := overlayGet(o, prop); ok {
				// Set only fails for index paths, which the allow-list does not contain.
				_ = c.Set(prop, v)
			}
		}
	}
	return c
}

// overlayGet looks prop up like lodash _.has/_.get for a "section.key" path: first as a literal
// top-level key, then nested. A present nil counts.
func overlayGet(o map[string]any, prop string) (any, bool) {
	if v, ok := o[prop]; ok {
		return v, true
	}
	section, key, _ := strings.Cut(prop, ".")
	m, ok := o[section].(map[string]any)
	if !ok {
		return nil, false
	}
	v, ok := m[key]
	return v, ok
}
