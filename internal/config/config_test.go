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

// Extra edge cases beyond scenarios_test.go: invalid YAML and the ErrNotExist chain.
func TestLoadErrors(t *testing.T) {
	noEnv := func(string) string { return "" }
	p := writeConfig(t, "a: [1,\n")
	if _, err := Load(p, noEnv); err == nil || !strings.Contains(err.Error(), "failed parsing config file: "+p) {
		t.Errorf("Load(invalid yaml) error = %v, want it to contain %q", err, "failed parsing config file: "+p)
	}
	missing := filepath.Join(t.TempDir(), "nope.yaml")
	if _, err := Load(missing, noEnv); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Load(missing) error = %v, want fs.ErrNotExist in chain", err)
	}
}

// Oracle: upstream bin/democratic-csi traverse: keys are not expanded.
func TestLoadExpandenvScope(t *testing.T) {
	cfg := loadString(t, "$HOST: $HOST\n", map[string]string{"HOST": "h"})
	runGetCases(t, cfg, []getCase{{"expanded key does not exist", "h", nil, false}})
}

func TestLoadNumberNormalisation(t *testing.T) {
	cfg := loadString(t, "c: 2.0\nd: 1e30\n", nil)
	runGetCases(t, cfg, []getCase{
		{"integral float", "c", int64(2), true},
		{"out of range float", "d", 1e30, true},
	})
}

func TestGetPaths(t *testing.T) {
	cfg := loadString(t, "items: [{name: a}]\nn: null\ns: x\nzfs: {}\n", nil)
	runGetCases(t, cfg, []getCase{
		{"index out of range", "items.1.name", nil, false},
		{"negative index", "items.-1", nil, false},
		{"through null", "n.b", nil, false},
		{"through scalar", "s.x", nil, false},
		{"missing", "zfs.missing", nil, false},
	})
}

func TestTypedGetters(t *testing.T) {
	cfg := loadString(t, "zfs: {datasetParentName: tank/k8s, n: 3, b: true}\n", nil)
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

func TestDriverAndInstanceID(t *testing.T) {
	cases := []struct {
		name         string
		yaml         string
		driver, inst string
	}{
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
