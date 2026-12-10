package version

import (
	"runtime/debug"
	"strings"
	"testing"
)

func TestFillFromBuildInfo(t *testing.T) {
	tests := []struct {
		name string
		in   Info
		bi   debug.BuildInfo
		want Info
	}{
		{
			name: "module version replaces dev without its v prefix",
			in:   Info{Version: "dev"},
			bi:   debug.BuildInfo{Main: debug.Module{Version: "v0.3.0"}},
			want: Info{Version: "0.3.0"},
		},
		{
			name: "pseudo-version keeps its shape minus the v",
			in:   Info{Version: "dev"},
			bi:   debug.BuildInfo{Main: debug.Module{Version: "v0.0.0-20261210120000-abcdef123456"}},
			want: Info{Version: "0.0.0-20261210120000-abcdef123456"},
		},
		{
			name: "devel module version keeps dev",
			in:   Info{Version: "dev"},
			bi:   debug.BuildInfo{Main: debug.Module{Version: "(devel)"}},
			want: Info{Version: "dev"},
		},
		{
			name: "ldflags win over vcs settings",
			in:   Info{Version: "v2.1.0", Commit: "abc", Date: "2026-01-01"},
			bi: debug.BuildInfo{Settings: []debug.BuildSetting{
				{Key: "vcs.revision", Value: "def"},
				{Key: "vcs.time", Value: "2027-01-01"},
			}},
			want: Info{Version: "v2.1.0", Commit: "abc", Date: "2026-01-01"},
		},
		{
			name: "vcs settings fill empty fields",
			in:   Info{Version: "dev"},
			bi: debug.BuildInfo{Settings: []debug.BuildSetting{
				{Key: "vcs.revision", Value: "def"},
				{Key: "vcs.time", Value: "2027-01-01"},
			}},
			want: Info{Version: "dev", Commit: "def", Date: "2027-01-01"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.in
			fillFromBuildInfo(&got, &tc.bi)
			if got != tc.want {
				t.Errorf("fillFromBuildInfo(%+v) = %+v, want %+v", tc.in, got, tc.want)
			}
		})
	}
}

func TestInfoString(t *testing.T) {
	i := Info{Version: "0.3.0", Commit: "0123456789abcdef", GoVersion: "go1.27.5", Platform: "linux/amd64"}
	got := i.String()
	want := "0.3.0 (commit 0123456789ab, go1.27.5, linux/amd64)"
	if got != want {
		t.Errorf("Info.String() = %q, want %q", got, want)
	}
	if s := (Info{Version: "dev"}).String(); !strings.Contains(s, "commit unknown") {
		t.Errorf("Info{}.String() = %q, want it to contain %q", s, "commit unknown")
	}
}
