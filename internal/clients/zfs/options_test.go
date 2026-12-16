package zfs

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/Supporterino/tarn/internal/config"
)

func loadYAML(t *testing.T, yaml string) *config.Config {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(yaml), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(path, func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestOptionsFromConfig(t *testing.T) {
	defaults := Options{Paths: Paths{ZFS: "zfs", Zpool: "zpool"}, Idempotent: true}
	tests := []struct {
		name string
		yaml string
		want Options
	}{
		{"All keys read", `
zfs:
  chroot: /host
  cli:
    sudoEnabled: true
    paths:
      zfs: /usr/local/sbin/zfs
`, Options{Paths: Paths{ZFS: "/usr/local/sbin/zfs", Zpool: "zpool"}, Sudo: true, Chroot: "/host", Idempotent: true}},
		{"All four paths", `
zfs:
  cli:
    paths: {zfs: /a, zpool: /b, sudo: /c, chroot: /d}
`, Options{Paths: Paths{ZFS: "/a", Zpool: "/b", Sudo: "/c", Chroot: "/d"}, Idempotent: true}},
		{"Missing section keeps defaults", "driver: zfs-generic-nfs\n", defaults},
		{"Null and empty keep defaults", "zfs:\n  chroot: \"\"\n  cli:\n    paths:\n      zfs: \"\"\n    sudoEnabled: null\n", defaults},
		{"String true is coerced to bool", "zfs: {cli: {sudoEnabled: \"true\"}}\n",
			Options{Paths: defaults.Paths, Sudo: true, Idempotent: true}},
	}
	for _, tc := range tests {
		t.Run("scenario: "+tc.name, func(t *testing.T) {
			got, err := OptionsFromConfig(loadYAML(t, tc.yaml), defaults)
			if err != nil {
				t.Fatalf("OptionsFromConfig error = %v", err)
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("OptionsFromConfig mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestOptionsFromConfigWrongType(t *testing.T) {
	tests := []struct{ name, yaml, key string }{
		{"paths string", "zfs: {cli: {paths: x}}\n", "zfs.cli.paths"},
		{"sudoEnabled number", "zfs: {cli: {sudoEnabled: 1}}\n", "zfs.cli.sudoEnabled"},
		{"path number", "zfs: {cli: {paths: {zpool: 5}}}\n", "zfs.cli.paths.zpool"},
		{"zfs scalar", "zfs: nope\n", `"zfs"`},
		{"cli list", "zfs: {cli: [a]}\n", "zfs.cli"},
		{"chroot bool", "zfs: {chroot: true}\n", "zfs.chroot"},
	}
	for _, tc := range tests {
		t.Run("scenario: Wrong type/"+tc.name, func(t *testing.T) {
			_, err := OptionsFromConfig(loadYAML(t, tc.yaml), Options{})
			if err == nil || !strings.Contains(err.Error(), tc.key) {
				t.Errorf("OptionsFromConfig error = %v, want one mentioning %s", err, tc.key)
			}
		})
	}
}

func TestOptionsWithDefaults(t *testing.T) {
	got := Options{Paths: Paths{ZFS: "zfs"}}.withDefaults()
	want := Options{
		Paths:   Paths{ZFS: "zfs", Zpool: DefaultZpoolPath, Sudo: DefaultSudoPath, Chroot: DefaultChrootPath},
		Timeout: DefaultTimeout,
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("withDefaults mismatch (-want +got):\n%s", diff)
	}
	if got := (Options{Timeout: -1}).withDefaults().Timeout; got != -1 {
		t.Errorf("withDefaults kept Timeout = %v, want -1", got)
	}
}
