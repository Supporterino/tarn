package node

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// volumeContext returns vc, or the derived volume_context of volumeID when vc is empty and
// [base.Base.VolumeContextDriver] selects a source. A lookup error is INTERNAL; a nil lookup
// result leaves vc as it was.
//
// Tarn addition: upstream's POSIX code never derives the context.
func (s *Service) volumeContext(ctx context.Context, volumeID string, vc map[string]string) (map[string]string, error) {
	if len(vc) > 0 || s.base.VolumeContextDriver() == "" {
		return vc, nil
	}
	derived, err := s.base.DerivedVolumeContext(ctx, volumeID)
	if err != nil {
		return nil, status.Error(codes.Internal, "derive volume_context: "+err.Error())
	}
	if derived == nil {
		return vc, nil
	}
	return derived, nil
}

// contextValue returns vc[key], or "undefined" when the key is absent, as JavaScript renders a
// missing property in a template string.
func contextValue(vc map[string]string, key string) string {
	if v, ok := vc[key]; ok {
		return v
	}
	return "undefined"
}
