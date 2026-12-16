package zfs

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

const compatibilityDoc = "../../../docs/compatibility.md"

// compatSection returns the text of §5 of docs/compatibility.md up to the next "## " heading.
func compatSection(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile(compatibilityDoc)
	if err != nil {
		t.Fatalf("read %s: %v", compatibilityDoc, err)
	}
	var section []string
	in := false
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "## ") {
			if in {
				break
			}
			in = strings.HasPrefix(line, "## 5. State stored on the storage system")
			continue
		}
		if in {
			section = append(section, line)
		}
	}
	if len(section) == 0 {
		t.Fatalf("section 5 not found in %s", compatibilityDoc)
	}
	return section
}

// scenario: Matches the compatibility contract
func TestPropertyConstantsMatchCompatibilityContract(t *testing.T) {
	f, err := parser.ParseFile(token.NewFileSet(), "properties.go", nil, 0)
	if err != nil {
		t.Fatalf("parse properties.go: %v", err)
	}
	var got []string
	for _, decl := range f.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok || gd.Tok != token.CONST {
			continue
		}
		for _, spec := range gd.Specs {
			vs := spec.(*ast.ValueSpec)
			for i, name := range vs.Names {
				lit, ok := vs.Values[i].(*ast.BasicLit)
				if !name.IsExported() || !ok || lit.Kind != token.STRING {
					continue
				}
				v, err := strconv.Unquote(lit.Value)
				if err != nil {
					t.Fatalf("unquote %s: %v", name.Name, err)
				}
				if strings.HasPrefix(v, "democratic-csi:") {
					got = append(got, v)
				}
			}
		}
	}

	var want []string
	inBlock, done := false, false
	for _, line := range compatSection(t) {
		switch {
		case done:
		case strings.HasPrefix(line, "```"):
			inBlock = !inBlock
			done = !inBlock
		case inBlock:
			if s := strings.TrimSpace(line); s != "" {
				want = append(want, s)
			}
		}
	}

	slices.Sort(got)
	slices.Sort(want)
	if len(want) != 21 {
		t.Errorf("section 5 lists %d property names, want 21", len(want))
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("property constants differ from docs/compatibility.md section 5 (-want +got):\n%s", diff)
	}
}

// scenario: Sample values
func TestPropertySampleValues(t *testing.T) {
	tests := []struct{ name, got, want string }{
		{"SuccessPropertyName", SuccessPropertyName, "democratic-csi:provision_success"},
		{"ShareVolumeContextPropertyName", ShareVolumeContextPropertyName, "democratic-csi:csi_share_volume_context"},
		{"FreenasISCSITargetToExtentIDPropertyName", FreenasISCSITargetToExtentIDPropertyName, "democratic-csi:freenas_iscsi_targettoextent_id"},
	}
	for _, tc := range tests {
		if tc.got != tc.want {
			t.Errorf("%s = %q, want %q", tc.name, tc.got, tc.want)
		}
	}
}

// scenario: Prefix values
func TestSnapshotPrefixValues(t *testing.T) {
	section := strings.Join(compatSection(t), "\n")
	tests := []struct{ name, got, want string }{
		{"VolumeSourceCloneSnapshotPrefix", VolumeSourceCloneSnapshotPrefix, "volume-source-for-volume-"},
		{"VolumeSourceDetachedSnapshotPrefix", VolumeSourceDetachedSnapshotPrefix, "volume-source-for-snapshot-"},
	}
	for _, tc := range tests {
		if tc.got != tc.want {
			t.Errorf("%s = %q, want %q", tc.name, tc.got, tc.want)
		}
		if !strings.Contains(section, tc.want) {
			t.Errorf("docs/compatibility.md section 5 does not contain %q", tc.want)
		}
	}
}
