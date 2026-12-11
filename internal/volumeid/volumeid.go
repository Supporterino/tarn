package volumeid

import (
	"errors"
	"fmt"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/Supporterino/tarn/internal/tmpl"
)

// Options carries the _private.csi.volume settings that shape volume ids.
type Options struct {
	// IDTemplate is _private.csi.volume.idTemplate, a Handlebars template over {name, parameters}.
	IDTemplate string
	// HashStrategy is _private.csi.volume.idHash.strategy (md5, crc8, crc16, crc32 or empty).
	HashStrategy string
	// Renderer renders IDTemplate; it is required when IDTemplate is set.
	Renderer *tmpl.Renderer
}

// FromName derives the volume id for a CreateVolume name: template, then hash, then [Validate].
// Template render failures are plain errors; every other failure is an InvalidArgument status.
//
// Ported from src/driver/index.js getVolumeIdFromCall.
func FromName(name string, params map[string]string, opts Options) (string, error) {
	if name == "" {
		return "", status.Error(codes.InvalidArgument, "volume name is required")
	}
	id := name
	if opts.IDTemplate != "" {
		if opts.Renderer == nil {
			return "", errors.New("volume id template set without a renderer")
		}
		p := make(map[string]any, len(params))
		for k, v := range params {
			p[k] = v
		}
		out, err := opts.Renderer.Render(opts.IDTemplate, map[string]any{"name": name, "parameters": p})
		if err != nil {
			return "", fmt.Errorf("render volume id template: %w", err)
		}
		if out == "" {
			return "", status.Error(codes.InvalidArgument, "generated volume_id is empty, idTemplate may be invalid")
		}
		id = out
	}
	if opts.HashStrategy != "" {
		var err error
		if id, err = Hash(opts.HashStrategy, id); err != nil {
			return "", err
		}
	}
	if err := Validate(id); err != nil {
		return "", err
	}
	return id, nil
}
