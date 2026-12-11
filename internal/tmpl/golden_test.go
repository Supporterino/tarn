package tmpl

import (
	"encoding/json"
	"os"
	"testing"
)

// scenario: Every vector
func TestRenderGoldenVectors(t *testing.T) {
	raw, err := os.ReadFile("testdata/upstream-golden.json")
	if err != nil {
		t.Fatal(err)
	}
	var golden struct {
		Vectors []struct {
			Template string         `json:"template"`
			Context  map[string]any `json:"context"`
			Output   string         `json:"output"`
		} `json:"vectors"`
	}
	if err := json.Unmarshal(raw, &golden); err != nil {
		t.Fatalf("decode golden file: %v", err)
	}
	if len(golden.Vectors) == 0 {
		t.Fatal("golden file has no vectors")
	}
	r := NewRenderer()
	for _, v := range golden.Vectors {
		t.Run(v.Template, func(t *testing.T) {
			got, err := r.Render(v.Template, v.Context)
			if err != nil {
				t.Fatalf("Render(%q) error = %v", v.Template, err)
			}
			if got != v.Output {
				t.Errorf("Render(%q) = %q, want %q", v.Template, got, v.Output)
			}
		})
	}
}
