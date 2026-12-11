package tmpl

import (
	"fmt"
	"sync"
	"testing"
)

func TestRenderEscaping(t *testing.T) {
	const weird = "a&b<c>\"d'e`f=g"
	data := map[string]any{"parameters": map[string]any{"weird": weird}}
	tests := []struct {
		name     string
		template string
		want     string
	}{
		// scenario: Escaped value
		{"Escaped value", "{{ parameters.weird }}", "a&amp;b&lt;c&gt;&quot;d&#x27;e&#x60;f&#x3D;g"},
		// scenario: Triple-stash not escaped
		{"Triple-stash not escaped", "{{{ parameters.weird }}}", weird},
	}
	r := NewRenderer()
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := r.Render(tc.template, data)
			if err != nil {
				t.Fatalf("Render(%q) error = %v", tc.template, err)
			}
			if got != tc.want {
				t.Errorf("Render(%q) = %q, want %q", tc.template, got, tc.want)
			}
		})
	}
}

func TestRenderGoldenScenarios(t *testing.T) {
	pvc := map[string]any{"parameters": map[string]any{
		"csi.storage.k8s.io/pvc/namespace": "db",
		"csi.storage.k8s.io/pvc/name":      "data-postgres-0",
	}}
	tests := []struct {
		name     string
		template string
		data     map[string]any
		want     string
	}{
		{
			"Segment literal",
			"{{ parameters.[csi.storage.k8s.io/pvc/namespace] }}-{{ parameters.[csi.storage.k8s.io/pvc/name] }}",
			pvc, "db-data-postgres-0",
		},
		{"Missing value", "{{ parameters.missing }}", pvc, ""},
		{
			"Conditional with value",
			"{{#if parameters.fsType}}fs-{{ parameters.fsType }}{{else}}nofs{{/if}}",
			map[string]any{"parameters": map[string]any{"fsType": "ext4"}}, "fs-ext4",
		},
		{
			"Conditional without value",
			"{{#if parameters.fsType}}fs-{{ parameters.fsType }}{{else}}nofs{{/if}}",
			map[string]any{"parameters": map[string]any{}}, "nofs",
		},
	}
	r := NewRenderer()
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := r.Render(tc.template, tc.data)
			if err != nil {
				t.Fatalf("Render(%q) error = %v", tc.template, err)
			}
			if got != tc.want {
				t.Errorf("Render(%q) = %q, want %q", tc.template, got, tc.want)
			}
		})
	}
}

// scenario: Compiled once
func TestRenderCompiledOnce(t *testing.T) {
	r := NewRenderer()
	for _, name := range []string{"a", "b", "c"} {
		got, err := r.Render("pv-{{ name }}", map[string]any{"name": name})
		if err != nil {
			t.Fatalf("Render(name=%q) error = %v", name, err)
		}
		if want := "pv-" + name; got != want {
			t.Errorf("Render(name=%q) = %q, want %q", name, got, want)
		}
	}
	if r.compiles != 1 {
		t.Errorf("compiles = %d after three renders of one template, want 1", r.compiles)
	}
}

// scenario: Parse error
func TestRenderParseError(t *testing.T) {
	r := NewRenderer()
	const bad = "{{#if name}}x"
	for i := 1; i <= 2; i++ {
		got, err := r.Render(bad, map[string]any{"name": "n"})
		if err == nil {
			t.Fatalf("Render(%q) error = nil, want parse error", bad)
		}
		if got != "" {
			t.Errorf("Render(%q) = %q, want empty string", bad, got)
		}
		// A failed template is not cached, so each attempt compiles again.
		if r.compiles != i {
			t.Errorf("compiles = %d after %d failed renders, want %d", r.compiles, i, i)
		}
	}
	if len(r.cache) != 0 {
		t.Errorf("cache has %d entries after failed parses, want 0", len(r.cache))
	}
}

// scenario: Concurrent renders
func TestRenderConcurrent(t *testing.T) {
	r := NewRenderer()
	var wg sync.WaitGroup
	errs := make(chan string, 16)
	for g := range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range 50 {
				id := fmt.Sprintf("%d-%d", g, i)
				// Same template from every goroutine, plus one distinct per goroutine.
				got, err := r.Render("pv-{{ name }}", map[string]any{"name": id})
				if err != nil || got != "pv-"+id {
					errs <- fmt.Sprintf("shared template: got %q, err %v, want %q", got, err, "pv-"+id)
					return
				}
				own := fmt.Sprintf("g%d-{{ name }}", g)
				got, err = r.Render(own, map[string]any{"name": id})
				if want := fmt.Sprintf("g%d-%s", g, id); err != nil || got != want {
					errs <- fmt.Sprintf("own template: got %q, err %v, want %q", got, err, want)
					return
				}
			}
		}()
	}
	wg.Wait()
	close(errs)
	for msg := range errs {
		t.Error(msg)
	}
	if want := 17; r.compiles != want {
		t.Errorf("compiles = %d, want %d", r.compiles, want)
	}
}

func ExampleRenderer_Render() {
	r := NewRenderer()
	out, err := r.Render("pv-{{ name }}", map[string]any{"name": "a&b"})
	fmt.Println(out, err)
	// Output: pv-a&amp;b <nil>
}
