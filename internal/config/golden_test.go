package config

import (
	"encoding/json"
	"os"
	"strconv"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// Oracle: upstream src/utils/general.js expandenv + JSON.parse (bin/democratic-csi).
func TestLoadExpandenvGolden(t *testing.T) {
	data, err := os.ReadFile("testdata/expandenv-golden.json")
	if err != nil {
		t.Fatal(err)
	}
	var golden struct {
		Env     map[string]string `json:"env"`
		Vectors []struct {
			Input string          `json:"input"`
			Value json.RawMessage `json:"value"`
		} `json:"vectors"`
	}
	if err := json.Unmarshal(data, &golden); err != nil {
		t.Fatal(err)
	}
	if len(golden.Vectors) == 0 {
		t.Fatal("golden file has no vectors")
	}
	getenv := func(k string) string { return golden.Env[k] }
	t.Run("Golden vectors", func(t *testing.T) {
		for _, v := range golden.Vectors {
			t.Run(v.Input, func(t *testing.T) {
				var want any
				dec := json.NewDecoder(bytesReader(v.Value))
				dec.UseNumber()
				if err := dec.Decode(&want); err != nil {
					t.Fatal(err)
				}
				want = normalise(want, getenv, false)
				// A JSON-quoted string is a valid YAML double-quoted scalar.
				cfg := loadString(t, "v: "+strconv.Quote(v.Input)+"\n", golden.Env)
				got, _ := cfg.Get("v")
				if diff := cmp.Diff(want, got); diff != "" {
					t.Errorf("Load(v: %q) value mismatch (-want +got):\n%s", v.Input, diff)
				}
			})
		}
	})
}
