package tmpl

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const raymondPath = "github.com/Supporterino/tarn/internal/tmpl/raymond"

// goImports calls fn with the file path and every import path of each .go file under root,
// skipping the directories the import rules do not cover.
func goImports(t *testing.T, root string, fn func(file, path string)) {
	t.Helper()
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case "reference", "testdata", ".git", ".factory":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), p, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, imp := range f.Imports {
			path, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				return err
			}
			fn(p, path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", root, err)
	}
}

// scenario: Only tmpl imports raymond
func TestOnlyTmplImportsRaymond(t *testing.T) {
	tmplDir := filepath.Join("..", "..", "internal", "tmpl") + string(filepath.Separator)
	goImports(t, filepath.Join("..", ".."), func(file, path string) {
		if strings.HasSuffix(file, "_test.go") || strings.HasPrefix(file, tmplDir) {
			return
		}
		if strings.HasPrefix(path, raymondPath) {
			t.Errorf("%s imports %s; only internal/tmpl may (ADR 0008)", file, path)
		}
	})
}

// scenario: Standard library only
func TestRaymondImportsStdlibOnly(t *testing.T) {
	n := 0
	goImports(t, "raymond", func(file, path string) {
		n++
		first, _, _ := strings.Cut(path, "/")
		if !strings.Contains(first, ".") || strings.HasPrefix(path, raymondPath) {
			return
		}
		t.Errorf("%s imports %s; vendored raymond may import only the standard library", file, path)
	})
	if n == 0 {
		t.Error("found no imports under internal/tmpl/raymond; walk is broken")
	}
}

// scenario: License kept
func TestRaymondLicenseKept(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("raymond", "LICENSE"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "The MIT License") {
		t.Error("internal/tmpl/raymond/LICENSE does not contain \"The MIT License\"")
	}
}
