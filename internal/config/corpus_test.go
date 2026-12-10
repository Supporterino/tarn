package config

import (
	"bytes"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"
)

func bytesReader(b []byte) io.Reader { return bytes.NewReader(b) }

// Oracle: every config upstream ships (examples and ci/configs) must load and select its driver.
func TestLoadUpstreamCorpus(t *testing.T) {
	root := filepath.Join("..", "..", "reference", "democratic-csi")
	files, err := filepath.Glob(filepath.Join(root, "examples", "*.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	err = filepath.WalkDir(filepath.Join(root, "ci", "configs"), func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(p, ".yaml") {
			files = append(files, p)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("upstream config corpus is empty")
	}
	t.Run("Every upstream config loads", func(t *testing.T) {
		for _, p := range files {
			t.Run(filepath.ToSlash(strings.TrimPrefix(p, root+string(filepath.Separator))), func(t *testing.T) {
				data, err := os.ReadFile(p)
				if err != nil {
					t.Fatal(err)
				}
				var plain struct {
					Driver string `yaml:"driver"`
				}
				if err := yaml.Unmarshal(data, &plain); err != nil {
					t.Fatalf("plain decode of %s: %v", p, err)
				}
				cfg, err := Load(p, func(string) string { return "" })
				if err != nil {
					t.Fatalf("Load(%s) error: %v", p, err)
				}
				if got := cfg.Driver(); got != plain.Driver {
					t.Errorf("Load(%s).Driver() = %q, want %q", p, got, plain.Driver)
				}
			})
		}
	})
}
