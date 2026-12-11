package config

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// scenario: Independent copies
func TestScenarioCloneIndependentCopies(t *testing.T) {
	orig := loadString(t, "driver: zfs-local-dataset\nzfs: {zvolBlocksize: 16K}\nlist: [a]\n", nil)
	clone := orig.Clone()

	if err := clone.Set("zfs.zvolBlocksize", "32K"); err != nil {
		t.Fatalf("Set error: %v", err)
	}
	list, ok := clone.Get("list")
	if !ok {
		t.Fatal(`clone.Get("list") not found`)
	}
	list.([]any)[0] = "b"

	runGetCases(t, orig, []getCase{
		{"original zvolBlocksize", "zfs.zvolBlocksize", "16K", true},
		{"original list", "list", []any{"a"}, true},
	})
	runGetCases(t, clone, []getCase{
		{"clone zvolBlocksize", "zfs.zvolBlocksize", "32K", true},
		{"clone list", "list", []any{"b"}, true},
	})
	if clone.Path() != orig.Path() || clone.Driver() != orig.Driver() {
		t.Errorf("Clone Path/Driver = %q, %q, want %q, %q", clone.Path(), clone.Driver(), orig.Path(), orig.Driver())
	}

	// Writing to the original must not reach the clone either.
	if err := orig.Set("zfs.zvolBlocksize", "64K"); err != nil {
		t.Fatalf("Set error: %v", err)
	}
	if got, _ := clone.Get("zfs.zvolBlocksize"); got != "32K" {
		t.Errorf("clone zfs.zvolBlocksize after original Set = %v, want 32K", got)
	}
}

// scenario: Index path rejected
func TestScenarioSetIndexPathRejected(t *testing.T) {
	cfg := loadString(t, "a: {b: 1}\n", nil)
	err := cfg.Set("a[0].b", 1)
	if err == nil || !strings.Contains(err.Error(), "a[0].b") {
		t.Fatalf(`Set("a[0].b") error = %v, want one naming the path`, err)
	}
	runGetCases(t, cfg, []getCase{{"unchanged", "a", map[string]any{"b": int64(1)}, true}})
}

// scenario: Creates intermediate maps
func TestScenarioSetCreatesIntermediateMaps(t *testing.T) {
	cfg := loadString(t, "driver: x\n", nil)
	if err := cfg.Set("zfs.zvolBlocksize", "8K"); err != nil {
		t.Fatalf("Set error: %v", err)
	}
	runGetCases(t, cfg, []getCase{
		{"leaf", "zfs.zvolBlocksize", "8K", true},
		{"parent", "zfs", map[string]any{"zvolBlocksize": "8K"}, true},
	})
}

func TestSetReplacesNonMapIntermediate(t *testing.T) {
	cfg := loadString(t, "zfs: scalar\nlist: [a]\n", nil)
	for _, p := range []string{"zfs.x", "list.x"} {
		if err := cfg.Set(p, 1); err != nil {
			t.Fatalf("Set(%q) error: %v", p, err)
		}
	}
	runGetCases(t, cfg, []getCase{
		{"scalar replaced", "zfs", map[string]any{"x": 1}, true},
		{"list replaced", "list", map[string]any{"x": 1}, true},
	})
}

// scenario: Null value
func TestScenarioSetNullValue(t *testing.T) {
	cfg := loadString(t, "zfs: {zvolBlocksize: 16K}\n", nil)
	if err := cfg.Set("zfs.zvolBlocksize", nil); err != nil {
		t.Fatalf("Set error: %v", err)
	}
	runGetCases(t, cfg, []getCase{{"present null", "zfs.zvolBlocksize", nil, true}})
}

func TestCloneDeepCopiesNested(t *testing.T) {
	orig := loadString(t, "a: {b: [{c: 1}, [x]]}\n", nil)
	clone := orig.Clone()
	if diff := cmp.Diff(orig.tree, clone.tree); diff != "" {
		t.Errorf("Clone tree mismatch (-orig +clone):\n%s", diff)
	}
	if err := clone.Set("a.b", nil); err != nil {
		t.Fatalf("Set error: %v", err)
	}
	v, _ := orig.Get("a.b[0]")
	v.(map[string]any)["c"] = int64(2)
	if got, _ := clone.Get("a.b"); got != nil {
		t.Errorf("clone a.b = %v, want nil", got)
	}
}
