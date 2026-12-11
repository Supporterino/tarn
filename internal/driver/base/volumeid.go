package base

import (
	"fmt"

	"github.com/Supporterino/tarn/internal/volumeid"
)

// VolumeID derives the volume id of a CreateVolume name using the _private.csi.volume.idTemplate
// and _private.csi.volume.idHash.strategy settings of the config. A setting that is neither a
// string nor null is a plain error naming its key.
//
// Ported from src/driver/index.js getVolumeIdFromCall.
func (b *Base) VolumeID(name string, params map[string]string) (string, error) {
	tmplText, err := b.privateString("_private.csi.volume.idTemplate")
	if err != nil {
		return "", err
	}
	strategy, err := b.privateString("_private.csi.volume.idHash.strategy")
	if err != nil {
		return "", err
	}
	return volumeid.FromName(name, params, volumeid.Options{IDTemplate: tmplText, HashStrategy: strategy, Renderer: b.renderer})
}

// privateString reads an optional string setting; missing, null and "" are all "".
func (b *Base) privateString(key string) (string, error) {
	v, ok := b.cfg.Get(key)
	if !ok || v == nil {
		return "", nil
	}
	s, ok := v.(string)
	if !ok {
		return "", fmt.Errorf("invalid value %v in %s: want a string", v, key)
	}
	return s, nil
}
