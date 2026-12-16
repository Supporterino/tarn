package zfs

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// readFixture returns testdata/name without its leading "#" comment lines.
func readFixture(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, l := range strings.Split(string(raw), "\n") {
		if !strings.HasPrefix(l, "#") {
			lines = append(lines, l)
		}
	}
	return strings.Join(lines, "\n")
}

func TestParseTable(t *testing.T) {
	t.Run("scenario: Recorded output", func(t *testing.T) {
		props := DefaultZFSListProperties()
		res := ParseTable(readFixture(t, "zfs-list-Hp.txt"), props)
		if !slices.Equal(res.Properties, props) {
			t.Errorf("Properties = %v, want %v", res.Properties, props)
		}
		if len(res.Rows) != 3 || len(res.Indexed) != 3 {
			t.Fatalf("rows = %d, indexed = %d, want 3, 3", len(res.Rows), len(res.Indexed))
		}
		for i, row := range res.Rows {
			if len(row) != 6 {
				t.Errorf("Rows[%d] has %d columns, want 6", i, len(row))
			}
		}
		for _, p := range []string{"used", "avail"} {
			if _, ok := res.Indexed[0][p].Int64(); !ok {
				t.Errorf("Indexed[0][%q].Int64() ok = false, want true", p)
			}
		}
		if n, _ := res.Indexed[0]["used"].Int64(); n != 1073872896 {
			t.Errorf("Indexed[0][used] = %d, want 1073872896", n)
		}
		vol := res.Indexed[2]
		if vol["name"] != "tank/v" || vol["mountpoint"] != "-" || vol["mountpoint"].IsSet() {
			t.Errorf("volume row = %v, want name tank/v and unset mountpoint %q", vol, "-")
		}
	})

	t.Run("scenario: JSON user property value", func(t *testing.T) {
		const prop = "democratic-csi:csi_share_volume_context"
		const want = `{"node_attach_driver":"nfs","server":"h","share":"/mnt/tank/a"}`
		res := ParseTable(readFixture(t, "zfs-list-Hp-context.txt"), []string{"name", prop})
		if len(res.Indexed) != 1 {
			t.Fatalf("Indexed has %d rows, want 1", len(res.Indexed))
		}
		if got := string(res.Indexed[0][prop]); got != want {
			t.Errorf("Indexed[0][%q] = %q, want %q", prop, got, want)
		}
	})

	t.Run("scenario: Missing column", func(t *testing.T) {
		res := ParseTable("x\ty", []string{"a", "b", "c"})
		want := []map[string]Value{{"a": "x", "b": "y", "c": ""}}
		if diff := cmp.Diff(want, res.Indexed); diff != "" {
			t.Errorf("ParseTable Indexed (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff([][]string{{"x", "y"}}, res.Rows); diff != "" {
			t.Errorf("ParseTable Rows (-want +got):\n%s", diff)
		}
	})

	t.Run("scenario: Empty and blank output", func(t *testing.T) {
		for _, in := range []string{"", "  \n\t\n ", "\n"} {
			res := ParseTable(in, []string{"a"})
			if len(res.Rows) != 0 || len(res.Indexed) != 0 || !slices.Equal(res.Properties, []string{"a"}) {
				t.Errorf("ParseTable(%q) = %+v, want no rows and Properties [a]", in, res)
			}
		}
	})

	t.Run("scenario: Blank lines and surrounding newline", func(t *testing.T) {
		res := ParseTable("\na\tb\n\nc\td\n\n", []string{"x", "y"})
		if diff := cmp.Diff([][]string{{"a", "b"}, {"c", "d"}}, res.Rows); diff != "" {
			t.Errorf("ParseTable Rows (-want +got):\n%s", diff)
		}
	})

	t.Run("scenario: Properties are copied", func(t *testing.T) {
		props := []string{"a", "b"}
		res := ParseTable("1\t2", props)
		props[0] = "z"
		if res.Properties[0] != "a" {
			t.Errorf("Properties[0] = %q after caller mutation, want %q", res.Properties[0], "a")
		}
	})
}

func TestParsePropertyList(t *testing.T) {
	t.Run("scenario: Recorded output", func(t *testing.T) {
		res := ParsePropertyList(readFixture(t, "zfs-get-Hp.txt"))
		a := res["tank/a"]
		if a["origin"].Value.IsSet() {
			t.Errorf(`res["tank/a"]["origin"].Value.IsSet() = true, want false`)
		}
		if n, ok := a["refquota"].Value.Int64(); n != 0 || !ok {
			t.Errorf(`res["tank/a"]["refquota"].Value.Int64() = %d, %v, want 0, true`, n, ok)
		}
		want := map[string]Property{
			"mountpoint":                     {Value: "/tank/a", Received: "-", Source: "default"},
			"origin":                         {Value: "-", Received: "-", Source: "-"},
			"refquota":                       {Value: "0", Received: "-", Source: "default"},
			"compression":                    {Value: "lz4", Received: "-", Source: "local"},
			"democratic-csi:csi_volume_name": {Value: "pvc-1", Received: "-", Source: "inherited from tank"},
		}
		if diff := cmp.Diff(want, a); diff != "" {
			t.Errorf("ParsePropertyList tank/a (-want +got):\n%s", diff)
		}
	})

	t.Run("scenario: Unset user property", func(t *testing.T) {
		res := ParsePropertyList("tank/a\tdemocratic-csi:csi_volume_name\t-\t-\t-")
		p := res["tank/a"]["democratic-csi:csi_volume_name"]
		if p.Value.IsSet() || p.Received.IsSet() || p.Source != "-" {
			t.Errorf("property = %+v, want unset Value and Received and Source %q", p, "-")
		}
	})

	t.Run("scenario: Short and empty lines", func(t *testing.T) {
		res := ParsePropertyList("\ntank/a\tx\tv\n\njunk\n")
		want := map[string]map[string]Property{"tank/a": {"x": {Value: "v"}}}
		if diff := cmp.Diff(want, res); diff != "" {
			t.Errorf("ParsePropertyList (-want +got):\n%s", diff)
		}
		if got := ParsePropertyList("  \n"); len(got) != 0 {
			t.Errorf("ParsePropertyList(blank) = %v, want empty", got)
		}
	})
}
