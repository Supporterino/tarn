package config

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// writeConfig writes content to a temp YAML file and returns its path.
func writeConfig(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	return p
}

func loadString(t *testing.T, content string, env map[string]string) *Config {
	t.Helper()
	cfg, err := Load(writeConfig(t, content), func(k string) string { return env[k] })
	if err != nil {
		t.Fatalf("Load(%q) error: %v", content, err)
	}
	return cfg
}

type getCase struct {
	name string
	path string
	want any
	ok   bool
}

func runGetCases(t *testing.T, cfg *Config, cases []getCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := cfg.Get(tc.path)
			if ok != tc.ok || cmp.Diff(tc.want, got) != "" {
				t.Errorf("Get(%q) = %#v, %v, want %#v, %v", tc.path, got, ok, tc.want, tc.ok)
			}
		})
	}
}

// Ported from bin/democratic-csi: yaml.load with js-yaml 4 (YAML 1.2 core schema).
func TestLoadYAML12Scalars(t *testing.T) {
	cfg := loadString(t, "a: yes\nb: no\nc: on\nd: off\ne: true\n", nil)
	runGetCases(t, cfg, []getCase{
		{"yes is a string", "a", "yes", true},
		{"no is a string", "b", "no", true},
		{"on is a string", "c", "on", true},
		{"off is a string", "d", "off", true},
		{"true is a bool", "e", true, true},
	})
}

func TestLoadMergeKeys(t *testing.T) {
	cfg := loadString(t, "base: &b {x: 1}\nderived: {<<: *b, y: 2}\n", nil)
	runGetCases(t, cfg, []getCase{
		{"merged key", "derived.x", int64(1), true},
		{"own key", "derived.y", int64(2), true},
	})
}

func TestLoadUnknownKeysKept(t *testing.T) {
	cfg := loadString(t, "driver: nfs-client\nsomeOtherDriverSection: {x: 1}\n", nil)
	runGetCases(t, cfg, []getCase{{"unknown section", "someOtherDriverSection.x", int64(1), true}})
}

func TestLoadErrors(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "nope.yaml")
	cases := []struct {
		name string
		path string
	}{
		{"missing file", missing},
		{"invalid yaml", writeConfig(t, "a: [1,\n")},
		{"empty file", writeConfig(t, "")},
		{"not a mapping", writeConfig(t, "- a\n")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Load(tc.path, func(string) string { return "" })
			if err == nil || !strings.Contains(err.Error(), "failed parsing config file: "+tc.path) {
				t.Errorf("Load(%q) error = %v, want it to contain %q", tc.path, err, "failed parsing config file: "+tc.path)
			}
		})
	}
	_, err := Load(missing, func(string) string { return "" })
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Load(missing) error = %v, want fs.ErrNotExist in chain", err)
	}
}

// Oracle: upstream bin/democratic-csi traverse: keys are not expanded, values at any depth are.
func TestLoadExpandenvScope(t *testing.T) {
	cfg := loadString(t, "$HOST: $HOST\nlist: [\"${PORT}\", {inner: \"${FLAG}\"}]\nport: 443\nratio: 1.5\n",
		map[string]string{"HOST": "h", "PORT": "443", "FLAG": "true"})
	runGetCases(t, cfg, []getCase{
		{"map keys are not expanded", "$HOST", "h", true},
		{"expanded key does not exist", "h", nil, false},
		{"sequence string coerced", "list.0", int64(443), true},
		{"nested string coerced", "list.1.inner", true, true},
		{"int untouched", "port", int64(443), true},
		{"float untouched", "ratio", 1.5, true},
	})
}

func TestLoadNumberNormalisation(t *testing.T) {
	cfg := loadString(t, "a: 443\nb: \"443\"\nc: 2.0\nd: 1e30\n", nil)
	runGetCases(t, cfg, []getCase{
		{"yaml int", "a", int64(443), true},
		{"json int", "b", int64(443), true},
		{"integral float", "c", int64(2), true},
		{"out of range float", "d", 1e30, true},
	})
}

func TestGetPaths(t *testing.T) {
	cfg := loadString(t, `
zfs: {datasetParentName: tank/k8s}
items: [{name: a}]
a.b: 1
n: null
s: x
_private: {csi: {volume: {idTemplate: "{{ name }}"}}}
`, nil)
	runGetCases(t, cfg, []getCase{
		{"dotted", "zfs.datasetParentName", "tank/k8s", true},
		{"bracket index", "items[0].name", "a", true},
		{"plain index", "items.0.name", "a", true},
		{"index out of range", "items.1.name", nil, false},
		{"negative index", "items.-1", nil, false},
		{"top-level dotted key", "a.b", int64(1), true},
		{"present null", "n", nil, true},
		{"through null", "n.b", nil, false},
		{"through scalar", "s.x", nil, false},
		{"missing", "zfs.missing", nil, false},
		{"private key", "_private.csi.volume.idTemplate", "{{ name }}", true},
	})
}

func TestTypedGetters(t *testing.T) {
	cfg := loadString(t, "zfs: {datasetParentName: tank/k8s, n: 3, b: true}\n", nil)
	if s, ok := cfg.GetString("zfs.missing"); s != "" || ok {
		t.Errorf("GetString(missing) = %q, %v, want \"\", false", s, ok)
	}
	if n, ok := cfg.GetInt("zfs.datasetParentName"); n != 0 || ok {
		t.Errorf("GetInt(string) = %d, %v, want 0, false", n, ok)
	}
	if s, ok := cfg.GetString("zfs.datasetParentName"); s != "tank/k8s" || !ok {
		t.Errorf("GetString = %q, %v, want tank/k8s, true", s, ok)
	}
	if n, ok := cfg.GetInt("zfs.n"); n != 3 || !ok {
		t.Errorf("GetInt = %d, %v, want 3, true", n, ok)
	}
	if b, ok := cfg.GetBool("zfs.b"); !b || !ok {
		t.Errorf("GetBool = %v, %v, want true, true", b, ok)
	}
	if b, ok := cfg.GetBool("zfs.n"); b || ok {
		t.Errorf("GetBool(int) = %v, %v, want false, false", b, ok)
	}
}

func TestGetIntIntegralFloat(t *testing.T) {
	cfg := &Config{tree: map[string]any{"f": float64(7), "g": 7.5}}
	if n, ok := cfg.GetInt("f"); n != 7 || !ok {
		t.Errorf("GetInt(7.0) = %d, %v, want 7, true", n, ok)
	}
	if n, ok := cfg.GetInt("g"); n != 0 || ok {
		t.Errorf("GetInt(7.5) = %d, %v, want 0, false", n, ok)
	}
}

type zfsSection struct {
	DatasetParentName string `json:"datasetParentName"`
}

func TestDecode(t *testing.T) {
	cfg := loadString(t, "zfs: {datasetParentName: tank/k8s, other: 1}\nbad: x\n", nil)
	t.Run("section with unknown fields", func(t *testing.T) {
		var s zfsSection
		if err := cfg.Decode("zfs", &s); err != nil || s.DatasetParentName != "tank/k8s" {
			t.Errorf("Decode(zfs) = %+v, %v, want tank/k8s, nil", s, err)
		}
	})
	t.Run("missing section leaves value unchanged", func(t *testing.T) {
		s := zfsSection{DatasetParentName: "keep"}
		if err := cfg.Decode("nfs", &s); err != nil || s.DatasetParentName != "keep" {
			t.Errorf("Decode(nfs) = %+v, %v, want unchanged, nil", s, err)
		}
	})
	t.Run("type mismatch names the path", func(t *testing.T) {
		var s zfsSection
		err := cfg.Decode("bad", &s)
		if err == nil || !strings.Contains(err.Error(), `"bad"`) {
			t.Errorf("Decode(bad) error = %v, want it to name the path", err)
		}
	})
}

func TestDriverAndInstanceID(t *testing.T) {
	cases := []struct {
		name         string
		yaml         string
		driver, inst string
	}{
		{"set", "driver: zfs-generic-nfs\ninstance_id: \"1\"\n", "zfs-generic-nfs", "1"},
		{"missing", "x: 1\n", "", ""},
		{"driver not a string", "driver: 5\ninstance_id: null\n", "", ""},
		{"string instance", "instance_id: prod-a\n", "", "prod-a"},
		{"float instance", "instance_id: 1.5\n", "", "1.5"},
		{"bool instance", "instance_id: true\n", "", "true"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := loadString(t, tc.yaml, nil)
			if got := cfg.Driver(); got != tc.driver {
				t.Errorf("Driver() = %q, want %q", got, tc.driver)
			}
			if got := cfg.InstanceID(); got != tc.inst {
				t.Errorf("InstanceID() = %q, want %q", got, tc.inst)
			}
		})
	}
}

func TestPathResolvesSymlinks(t *testing.T) {
	dir := t.TempDir()
	realFile := filepath.Join(dir, "real.yaml")
	if err := os.WriteFile(realFile, []byte("driver: x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link.yaml")
	if err := os.Symlink(realFile, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	cfg, err := Load(link, func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	want, err := filepath.EvalSymlinks(realFile)
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.Path(); got != want {
		t.Errorf("Path() = %q, want %q", got, want)
	}
}

func TestExpandenvAndCoerceEdges(t *testing.T) {
	env := func(k string) string { return map[string]string{"A": "1"}[k] }
	for _, tc := range []struct{ in, want string }{
		{"$A$A", "11"}, {"${A", "1"}, {"a-$A-b", "a-1-b"}, {"$", "$"}, {"$9", "$9"},
	} {
		if got := expandenv(tc.in, env); got != tc.want {
			t.Errorf("expandenv(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
	for _, in := range []string{"", "1 2", "[1,2", "{'a':1}", "01", "+1", "NaN", "\u00a042"} {
		if v, ok := coerce(in); ok {
			t.Errorf("coerce(%q) = %#v, true, want not JSON", in, v)
		}
	}
}
