// Package version reports the build version of the democratic-csi binaries.
//
// Release builds set Version, Commit and Date with -ldflags "-X"; development builds fall
// back to the module and VCS data embedded by the Go toolchain. Versions are reported without
// a "v" prefix (ADR 0017), whatever their source.
package version

import (
	"fmt"
	"runtime"
	"runtime/debug"
	"strings"
)

// Version, Commit and Date are overridden at link time by release builds, for example
// -ldflags "-X github.com/Supporterino/tarn/internal/version.Version=0.1.0".
var (
	Version = "dev"
	Commit  = ""
	Date    = ""
)

// Info describes one build of a binary.
type Info struct {
	Version   string
	Commit    string
	Date      string
	GoVersion string
	Platform  string
}

// Get returns the build information of the running binary.
func Get() Info {
	info := Info{
		Version:   strings.TrimPrefix(Version, "v"),
		Commit:    Commit,
		Date:      Date,
		GoVersion: runtime.Version(),
		Platform:  runtime.GOOS + "/" + runtime.GOARCH,
	}
	if bi, ok := debug.ReadBuildInfo(); ok {
		fillFromBuildInfo(&info, bi)
	}
	return info
}

// fillFromBuildInfo fills the fields that link-time flags left empty from bi.
func fillFromBuildInfo(info *Info, bi *debug.BuildInfo) {
	if info.Version == "dev" && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		info.Version = strings.TrimPrefix(bi.Main.Version, "v")
	}
	for _, s := range bi.Settings {
		switch s.Key {
		case "vcs.revision":
			if info.Commit == "" {
				info.Commit = s.Value
			}
		case "vcs.time":
			if info.Date == "" {
				info.Date = s.Value
			}
		}
	}
}

// String formats the build information on one line.
func (i Info) String() string {
	commit := i.Commit
	if len(commit) > 12 {
		commit = commit[:12]
	}
	if commit == "" {
		commit = "unknown"
	}
	return fmt.Sprintf("%s (commit %s, %s, %s)", i.Version, commit, i.GoVersion, i.Platform)
}
