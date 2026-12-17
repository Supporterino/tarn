package node

import (
	"context"
	"testing"

	"github.com/google/go-cmp/cmp"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/Supporterino/tarn/internal/driver/base"
)

func TestVolumeContext(t *testing.T) {
	ctx := context.Background()
	sanity := map[string]string{"CSI_SANITY": "1"}
	lookup := func(k string) (string, bool) { v, ok := sanity[k]; return v, ok }

	t.Run("derived from memory under csi-sanity", func(t *testing.T) { // scenario: Derived from memory under csi-sanity
		cache := base.NewVolumeContextCache(lookup, nil)
		want := map[string]string{"node_attach_driver": "hostpath", "path": "/data/v1"}
		if err := cache.Set(ctx, "v1", want); err != nil {
			t.Fatal(err)
		}
		s := newTestService(t, newHost(t), newTestBase(t, "", "1.5.0", sanity, cache))
		got, err := s.volumeContext(ctx, "v1", nil)
		if err != nil {
			t.Fatalf("volumeContext() error = %v, want nil", err)
		}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("volumeContext() (-want +got):\n%s", diff)
		}
	})
	t.Run("request context wins", func(t *testing.T) {
		cache := base.NewVolumeContextCache(lookup, nil)
		if err := cache.Set(ctx, "v1", map[string]string{"path": "/cached"}); err != nil {
			t.Fatal(err)
		}
		s := newTestService(t, newHost(t), newTestBase(t, "", "1.5.0", sanity, cache))
		req := map[string]string{"path": "/request"}
		got, err := s.volumeContext(ctx, "v1", req)
		if err != nil || got["path"] != "/request" {
			t.Errorf("volumeContext() = %v, %v, want the request context", got, err)
		}
	})
	t.Run("nothing found leaves it empty", func(t *testing.T) {
		cache := base.NewVolumeContextCache(lookup, nil)
		s := newTestService(t, newHost(t), newTestBase(t, "", "1.5.0", sanity, cache))
		got, err := s.volumeContext(ctx, "unknown", nil)
		if err != nil || len(got) != 0 {
			t.Errorf("volumeContext() = %v, %v, want an empty context, nil", got, err)
		}
	})
	t.Run("no derivation source", func(t *testing.T) { // scenario: No derivation source
		s := newTestService(t, newHost(t), newTestBase(t, "", "1.5.0", nil, nil))
		got, err := s.volumeContext(ctx, "v1", nil)
		if err != nil || len(got) != 0 {
			t.Errorf("volumeContext() = %v, %v, want an empty context, nil", got, err)
		}
	})
	t.Run("kubernetes without pv finder", func(t *testing.T) { // scenario: Derivation failure is INTERNAL
		env := map[string]string{"KUBERNETES_SERVICE_HOST": "10.0.0.1"}
		s := newTestService(t, newHost(t), newTestBase(t, "", "1.5.0", env, nil))
		got, err := s.volumeContext(ctx, "v1", nil)
		if status.Code(err) != codes.Internal || got != nil {
			t.Errorf("volumeContext() = %v, %v, want nil and an INTERNAL status", got, err)
		}
	})
}

func TestContextValue(t *testing.T) {
	vc := map[string]string{"server": "10.0.0.1", "empty": ""}
	for key, want := range map[string]string{"server": "10.0.0.1", "empty": "", "share": "undefined"} {
		if got := contextValue(vc, key); got != want {
			t.Errorf("contextValue(%q) = %q, want %q", key, got, want)
		}
	}
}
