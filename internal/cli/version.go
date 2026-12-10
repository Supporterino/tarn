package cli

import (
	"strings"

	"github.com/Supporterino/tarn/internal/version"
)

// compatName is the upstream binary name the image keeps as a symlink to tarn.
const compatName = "democratic-csi"

// versionLine is the --version output; under the compatibility name it says so.
func versionLine(name string) string {
	line := "tarn " + version.Get().String()
	if strings.TrimSuffix(name, ".exe") == compatName {
		line += " (democratic-csi compatible)"
	}
	return line
}
