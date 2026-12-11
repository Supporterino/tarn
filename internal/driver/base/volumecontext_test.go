package base_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/google/go-cmp/cmp"
	corev1 "k8s.io/api/core/v1"

	"github.com/Supporterino/tarn/internal/config"
	"github.com/Supporterino/tarn/internal/driver/base"
	"github.com/Supporterino/tarn/internal/server"
)

var _ server.VolumeContextRecorder = (*base.VolumeContextCache)(nil)

type fakeFinder struct {
	pv     *corev1.PersistentVolume
	err    error
	driver string
	handle string
}

func (f *fakeFinder) FindPVByVolumeHandle(_ context.Context, driverName, handle string) (*corev1.PersistentVolume, error) {
	f.driver, f.handle = driverName, handle
	return f.pv, f.err
}

func mapLookup(m map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) { v, ok := m[k]; return v, ok }
}

func loadCfg(t *testing.T, yaml string) *config.Config {
	t.Helper()
	path := filepath.Join(t.TempDir(), "driver.yaml")
	if err := os.WriteFile(path, []byte(yaml), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(path, func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func debugLogger(buf *bytes.Buffer) *slog.Logger {
	return slog.New(slog.NewJSONHandler(buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
}

func messages(t *testing.T, buf *bytes.Buffer) []string {
	t.Helper()
	var out []string
	for _, line := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		if line == "" {
			continue
		}
		var rec struct {
			Msg string `json:"msg"`
		}
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			t.Fatal(err)
		}
		out = append(out, rec.Msg)
	}
	return out
}

func newBase(t *testing.T, yaml string, env map[string]string, o base.Options) *base.Base {
	t.Helper()
	o.LookupEnv = mapLookup(env)
	b, err := base.New(loadCfg(t, yaml), o)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestVolumeContextCacheSet(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name   string // scenario
		env    map[string]string
		stored bool
	}{
		{"Stored under csi-sanity", map[string]string{"CSI_SANITY": "1"}, true},
		{"Ignored outside csi-sanity unset", nil, false},
		{"Ignored outside csi-sanity zero", map[string]string{"CSI_SANITY": "0"}, false},
		{"Loose equality spaces", map[string]string{"CSI_SANITY": " 1 "}, true},
		{"Loose equality float", map[string]string{"CSI_SANITY": "1.0"}, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := base.NewVolumeContextCache(mapLookup(tc.env), nil)
			in := map[string]string{"a": "b"}
			if err := c.Set(ctx, "v1", in); err != nil {
				t.Fatalf("Set error = %v, want nil", err)
			}
			if err := c.Set(ctx, "v1", map[string]string{"a": "c"}); err != nil {
				t.Fatalf("second Set error = %v, want nil", err)
			}
			in["a"] = "mutated"
			got, ok := c.Get("v1")
			if ok != tc.stored {
				t.Fatalf("Get(v1) ok = %v, want %v", ok, tc.stored)
			}
			if !tc.stored {
				if got != nil {
					t.Errorf("Get(v1) = %v, want nil", got)
				}
				return
			}
			if diff := cmp.Diff(map[string]string{"a": "b"}, got); diff != "" {
				t.Errorf("Get(v1) (-want +got):\n%s", diff)
			}
			got["a"] = "x"
			if again, _ := c.Get("v1"); again["a"] != "b" {
				t.Errorf("Get(v1) returned a shared map, second Get = %v", again)
			}
		})
	}
}

func TestVolumeContextCacheDebugLine(t *testing.T) {
	// scenario: Debug line
	var buf bytes.Buffer
	c := base.NewVolumeContextCache(mapLookup(map[string]string{"CSI_SANITY": "1"}), debugLogger(&buf))
	_ = c.Set(context.Background(), "v1", map[string]string{"a": "b"})
	_ = c.Set(context.Background(), "v1", map[string]string{"a": "c"})
	want := []string{`setting volume_context_cache v1 {"a":"b"}`}
	if diff := cmp.Diff(want, messages(t, &buf)); diff != "" {
		t.Errorf("debug records (-want +got):\n%s", diff)
	}
}

func TestVolumeContextCacheConcurrent(t *testing.T) {
	c := base.NewVolumeContextCache(mapLookup(map[string]string{"CSI_SANITY": "1"}), nil)
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = c.Set(context.Background(), "v", map[string]string{"a": "b"})
			c.Get("v")
		}()
	}
	wg.Wait()
}

func driverYAML(d string) string {
	return "_private:\n  csi:\n    volume:\n      volumeContext:\n        driver: " + d + "\n"
}

func TestVolumeContextDriver(t *testing.T) {
	tests := []struct {
		name string // scenario
		yaml string
		env  map[string]string
		want string
	}{
		{"Config wins", driverYAML("memory"), map[string]string{"KUBERNETES_SERVICE_HOST": "10.0.0.1"}, "memory"},
		{"Kubernetes detected", "driver: x\n", map[string]string{"KUBERNETES_SERVICE_PORT": "443"}, "kubernetes"},
		{"csi-sanity", "driver: x\n", map[string]string{"CSI_SANITY": "1"}, "memory"},
		{"Nothing selected", "driver: x\n", nil, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			b := newBase(t, tc.yaml, tc.env, base.Options{})
			if got := b.VolumeContextDriver(); got != tc.want {
				t.Errorf("VolumeContextDriver() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestDerivedVolumeContext(t *testing.T) {
	ctx := context.Background()

	t.Run("Memory hit", func(t *testing.T) {
		cache := base.NewVolumeContextCache(mapLookup(map[string]string{"CSI_SANITY": "1"}), nil)
		_ = cache.Set(ctx, "v1", map[string]string{"server": "10.0.0.2"})
		b := newBase(t, driverYAML("memory"), nil, base.Options{VolumeContext: cache})
		got, err := b.DerivedVolumeContext(ctx, "v1")
		if err != nil {
			t.Fatal(err)
		}
		if diff := cmp.Diff(map[string]string{"server": "10.0.0.2"}, got); diff != "" {
			t.Errorf("DerivedVolumeContext(v1) (-want +got):\n%s", diff)
		}
	})

	t.Run("Kubernetes hit", func(t *testing.T) {
		pv := &corev1.PersistentVolume{Spec: corev1.PersistentVolumeSpec{PersistentVolumeSource: corev1.PersistentVolumeSource{
			CSI: &corev1.CSIPersistentVolumeSource{VolumeAttributes: map[string]string{"node_attach_driver": "nfs"}},
		}}}
		f := &fakeFinder{pv: pv}
		b := newBase(t, driverYAML("kubernetes"), nil, base.Options{CSIName: "org.democratic-csi.nfs", PVFinder: f})
		got, err := b.DerivedVolumeContext(ctx, "v1")
		if err != nil {
			t.Fatal(err)
		}
		if diff := cmp.Diff(map[string]string{"node_attach_driver": "nfs"}, got); diff != "" {
			t.Errorf("DerivedVolumeContext(v1) (-want +got):\n%s", diff)
		}
		if f.driver != "org.democratic-csi.nfs" || f.handle != "v1" {
			t.Errorf("finder got (%q, %q), want (org.democratic-csi.nfs, v1)", f.driver, f.handle)
		}
	})

	t.Run("Unknown driver", func(t *testing.T) {
		for yaml, want := range map[string]string{
			driverYAML("nomad"): "unknow derived volume context driver: nomad",
			"driver: x\n":       "unknow derived volume context driver: undefined",
		} {
			b := newBase(t, yaml, nil, base.Options{})
			_, err := b.DerivedVolumeContext(ctx, "v1")
			if err == nil || err.Error() != want {
				t.Errorf("DerivedVolumeContext error = %v, want %q", err, want)
			}
		}
	})

	t.Run("Finder error", func(t *testing.T) {
		forbidden := errors.New("forbidden")
		b := newBase(t, driverYAML("kubernetes"), nil, base.Options{PVFinder: &fakeFinder{err: forbidden}})
		_, err := b.DerivedVolumeContext(ctx, "v1")
		if !errors.Is(err, forbidden) {
			t.Errorf("DerivedVolumeContext error = %v, want it to wrap %v", err, forbidden)
		}
	})
}

func TestDerivedVolumeContextPrivateFallback(t *testing.T) {
	ctx := context.Background()
	private := driverYAML("memory") + "  volume_context:\n    v9:\n      node_attach_driver: iscsi\n      lun: 0\n      ro: true\n      ratio: 1.5\n      none: null\n"

	t.Run("Fallback after a miss", func(t *testing.T) {
		cache := base.NewVolumeContextCache(mapLookup(map[string]string{"CSI_SANITY": "1"}), nil)
		b := newBase(t, private, nil, base.Options{VolumeContext: cache})
		got, err := b.DerivedVolumeContext(ctx, "v9")
		if err != nil {
			t.Fatal(err)
		}
		want := map[string]string{"node_attach_driver": "iscsi", "lun": "0", "ro": "true", "ratio": "1.5", "none": "null"}
		if diff := cmp.Diff(want, got); diff != "" {
			t.Errorf("DerivedVolumeContext(v9) (-want +got):\n%s", diff)
		}
	})

	t.Run("Nothing anywhere", func(t *testing.T) {
		b := newBase(t, driverYAML("kubernetes"), nil, base.Options{PVFinder: &fakeFinder{}})
		got, err := b.DerivedVolumeContext(ctx, "v9")
		if err != nil || got != nil {
			t.Errorf("DerivedVolumeContext(v9) = %v, %v, want nil, nil", got, err)
		}
	})

	t.Run("Nested value", func(t *testing.T) {
		y := driverYAML("memory") + "  volume_context:\n    v9:\n      bad: {a: 1}\n"
		b := newBase(t, y, nil, base.Options{})
		_, err := b.DerivedVolumeContext(ctx, "v9")
		if err == nil || !strings.Contains(err.Error(), "bad") {
			t.Errorf("DerivedVolumeContext error = %v, want one naming key bad", err)
		}
	})

	t.Run("Debug lines", func(t *testing.T) {
		var buf bytes.Buffer
		b := newBase(t, driverYAML("memory"), nil, base.Options{Logger: debugLogger(&buf)})
		if _, err := b.DerivedVolumeContext(ctx, "v1"); err != nil {
			t.Fatal(err)
		}
		msgs := messages(t, &buf)
		const derived = "retrived derived volume_context " //nolint:misspell // upstream wording
		if len(msgs) != 2 || msgs[0] != "looking up volume_context using driver: memory" || !strings.HasPrefix(msgs[1], derived) {
			t.Errorf("debug records = %q, want lookup line then the derived line", msgs)
		}
	})
}

func TestVolumeContextCacheNilGet(t *testing.T) {
	var c *base.VolumeContextCache
	if vc, ok := c.Get("v1"); ok || vc != nil {
		t.Errorf("(*VolumeContextCache)(nil).Get = %v, %v, want nil, false", vc, ok)
	}
}
