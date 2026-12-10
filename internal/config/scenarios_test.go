package config

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Scenario-named tests for the driver-config spec. They use the same helpers as config_test.go
// and pin each spec scenario with its exact inputs and expected values.

func TestScenarioLoadTheDriverYAML(t *testing.T) {
	t.Run("YAML 1.2 booleans", func(t *testing.T) {
		cfg := loadString(t, "a: yes\nb: no\nc: on\nd: off\ne: true\n", nil)
		runGetCases(t, cfg, []getCase{
			{"a", "a", "yes", true},
			{"b", "b", "no", true},
			{"c", "c", "on", true},
			{"d", "d", "off", true},
			{"e", "e", true, true},
		})
	})
	t.Run("Merge keys", func(t *testing.T) {
		cfg := loadString(t, "base: &b {x: 1}\nderived: {<<: *b, y: 2}\n", nil)
		runGetCases(t, cfg, []getCase{
			{"derived.x", "derived.x", int64(1), true},
			{"derived.y", "derived.y", int64(2), true},
		})
	})
}

func TestScenarioUnknownKeysAreKept(t *testing.T) {
	t.Run("Unknown keys kept", func(t *testing.T) {
		cfg := loadString(t, "driver: nfs-client\nsomeOtherDriverSection: {x: 1}\n", nil)
		runGetCases(t, cfg, []getCase{
			{"driver", "driver", "nfs-client", true},
			{"someOtherDriverSection.x", "someOtherDriverSection.x", int64(1), true},
		})
	})
}

func TestScenarioLoadErrors(t *testing.T) {
	noEnv := func(string) string { return "" }
	t.Run("Missing file", func(t *testing.T) {
		p := filepath.Join(t.TempDir(), "does-not-exist.yaml")
		_, err := Load(p, noEnv)
		if err == nil || !strings.Contains(err.Error(), "failed parsing config file: "+p) {
			t.Errorf("Load(%q) error = %v, want it to contain %q", p, err, "failed parsing config file: "+p)
		}
	})
	t.Run("Not a mapping", func(t *testing.T) {
		for name, content := range map[string]string{"sequence": "- a\n", "empty": ""} {
			p := writeConfig(t, content)
			_, err := Load(p, noEnv)
			if err == nil || !strings.Contains(err.Error(), "failed parsing config file: "+p) {
				t.Errorf("Load(%s file) error = %v, want it to contain %q", name, err, "failed parsing config file: "+p)
			}
		}
	})
}

func TestScenarioExpandenvOfStringValues(t *testing.T) {
	t.Run("Map keys are not expanded", func(t *testing.T) {
		cfg := loadString(t, "$HOST: $HOST\n", map[string]string{"HOST": "h"})
		runGetCases(t, cfg, []getCase{
			{"literal key holds expanded value", "$HOST", "h", true},
			{"expanded key is absent", "h", nil, false},
		})
	})
	t.Run("Nested strings in sequences", func(t *testing.T) {
		cfg := loadString(t, "list: [\"${PORT}\", {inner: \"${FLAG}\"}]\n", map[string]string{"PORT": "443", "FLAG": "true"})
		runGetCases(t, cfg, []getCase{
			{"list.0", "list.0", int64(443), true},
			{"list.1.inner", "list.1.inner", true, true},
		})
	})
	t.Run("Non-string scalars untouched", func(t *testing.T) {
		cfg := loadString(t, "port: 443\nratio: 1.5\n", map[string]string{"port": "x", "ratio": "y"})
		runGetCases(t, cfg, []getCase{
			{"port", "port", int64(443), true},
			{"ratio", "ratio", 1.5, true},
		})
	})
}

func TestScenarioJSONCoercionNotableGoldenCases(t *testing.T) {
	t.Run("Notable golden cases", func(t *testing.T) {
		env := map[string]string{"HOST": "truenas.local", "PORT": "443", "FLAG": "true"}
		tests := []struct {
			input string
			want  any
		}{
			{"${PORT}", int64(443)},
			{"1e3", int64(1000)},
			{" 42 ", int64(42)},
			{"${FLAG}", true},
			{"null", nil},
			{"007", "007"},
			{"0x10", "0x10"},
			{`"quoted"`, "quoted"},
			{"pa$word", "pa"},
			{"$HOST}", "truenas.local"},
		}
		for _, tc := range tests {
			t.Run(tc.input, func(t *testing.T) {
				// A Go-quoted string is a valid YAML double-quoted scalar for these inputs.
				cfg := loadString(t, "v: "+strconv.Quote(tc.input)+"\n", env)
				runGetCases(t, cfg, []getCase{{"value", "v", tc.want, true}})
			})
		}
	})
}

func TestScenarioNumberNormalisation(t *testing.T) {
	t.Run("Same value from YAML and from JSON", func(t *testing.T) {
		cfg := loadString(t, "a: 443\nb: \"443\"\n", nil)
		runGetCases(t, cfg, []getCase{
			{"a", "a", int64(443), true},
			{"b", "b", int64(443), true},
		})
	})
}

func TestScenarioPathLookup(t *testing.T) {
	t.Run("Nested and indexed paths", func(t *testing.T) {
		cfg := loadString(t, "zfs: {datasetParentName: tank/k8s}\nitems: [{name: a}]\n", nil)
		runGetCases(t, cfg, []getCase{
			{"zfs.datasetParentName", "zfs.datasetParentName", "tank/k8s", true},
			{"items[0].name", "items[0].name", "a", true},
			{"items.0.name", "items.0.name", "a", true},
		})
	})
	t.Run("Top-level dotted key", func(t *testing.T) {
		cfg := loadString(t, "a.b: 1\n", nil)
		runGetCases(t, cfg, []getCase{{"a.b", "a.b", int64(1), true}})
	})
	t.Run("Private keys", func(t *testing.T) {
		cfg := loadString(t, "_private: {csi: {volume: {idTemplate: \"{{ name }}\"}}}\n", nil)
		runGetCases(t, cfg, []getCase{{"idTemplate", "_private.csi.volume.idTemplate", "{{ name }}", true}})
	})
}

func TestScenarioMissingPathsAndTypedGetters(t *testing.T) {
	t.Run("Missing and wrong type", func(t *testing.T) {
		cfg := loadString(t, "zfs: {datasetParentName: tank/k8s}\n", nil)
		if s, ok := cfg.GetString("zfs.missing"); s != "" || ok {
			t.Errorf("GetString(zfs.missing) = %q, %v, want \"\", false", s, ok)
		}
		if n, ok := cfg.GetInt("zfs.datasetParentName"); n != 0 || ok {
			t.Errorf("GetInt(zfs.datasetParentName) = %d, %v, want 0, false", n, ok)
		}
	})
	t.Run("Present null", func(t *testing.T) {
		cfg := loadString(t, "a: null\n", nil)
		runGetCases(t, cfg, []getCase{
			{"a is present null", "a", nil, true},
			{"a.b is missing", "a.b", nil, false},
		})
	})
}

type zfsSection struct {
	DatasetParentName string `json:"datasetParentName"`
}

func TestScenarioTypedSectionDecoding(t *testing.T) {
	t.Run("Decode a section", func(t *testing.T) {
		cfg := loadString(t, "zfs: {datasetParentName: tank/k8s, other: 1}\n", nil)
		var s zfsSection
		if err := cfg.Decode("zfs", &s); err != nil || s.DatasetParentName != "tank/k8s" {
			t.Errorf("Decode(zfs) = %+v, %v, want tank/k8s, nil", s, err)
		}
	})
	t.Run("Missing section", func(t *testing.T) {
		cfg := loadString(t, "zfs: {datasetParentName: tank/k8s}\n", nil)
		s := zfsSection{DatasetParentName: "prefilled"}
		if err := cfg.Decode("nfs", &s); err != nil || s.DatasetParentName != "prefilled" {
			t.Errorf("Decode(nfs) = %+v, %v, want unchanged, nil", s, err)
		}
	})
	t.Run("Type mismatch", func(t *testing.T) {
		cfg := loadString(t, "zfs: x\n", nil)
		var s zfsSection
		if err := cfg.Decode("zfs", &s); err == nil || !strings.Contains(err.Error(), "zfs") {
			t.Errorf("Decode(zfs) error = %v, want it to contain zfs", err)
		}
	})
}

func TestScenarioDriverAndInstanceID(t *testing.T) {
	t.Run("Driver and coerced instance id", func(t *testing.T) {
		cfg := loadString(t, "driver: zfs-generic-nfs\ninstance_id: \"1\"\n", nil)
		if got := cfg.Driver(); got != "zfs-generic-nfs" {
			t.Errorf("Driver() = %q, want zfs-generic-nfs", got)
		}
		if got := cfg.InstanceID(); got != "1" {
			t.Errorf("InstanceID() = %q, want 1", got)
		}
	})
	t.Run("Missing keys", func(t *testing.T) {
		cfg := loadString(t, "other: 1\n", nil)
		if got := cfg.Driver(); got != "" {
			t.Errorf("Driver() = %q, want empty", got)
		}
		if got := cfg.InstanceID(); got != "" {
			t.Errorf("InstanceID() = %q, want empty", got)
		}
	})
}

func TestScenarioRealPathOfTheConfigFile(t *testing.T) {
	t.Run("Symlinked config", func(t *testing.T) {
		dir := t.TempDir()
		real := filepath.Join(dir, "real.yaml")
		if err := os.WriteFile(real, []byte("driver: x\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		link := filepath.Join(dir, "link.yaml")
		if err := os.Symlink(real, link); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
		cfg, err := Load(link, func(string) string { return "" })
		if err != nil {
			t.Fatalf("Load(%q) error: %v", link, err)
		}
		want, err := filepath.EvalSymlinks(real)
		if err != nil {
			t.Fatal(err)
		}
		if got := cfg.Path(); got != want {
			t.Errorf("Path() = %q, want %q", got, want)
		}
	})
}

// Ported from bin/democratic-csi: traverse().forEach with this.update(v) walks the children of a
// node replaced by a parsed object or array.
func TestScenarioJSONCoercionNestedObject(t *testing.T) {
	t.Run("Nested strings in a coerced object are coerced again", func(t *testing.T) {
		env := map[string]string{"PORT": "443"}
		cfg := loadString(t, `opts: '{"port":"443","list":["${PORT}","x"]}'`+"\n", env)
		runGetCases(t, cfg, []getCase{
			{"port", "opts.port", int64(443), true},
			{"list0", "opts.list[0]", int64(443), true},
			{"list1", "opts.list[1]", "x", true},
		})
	})
}
