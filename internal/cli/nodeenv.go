package cli

import (
	"slices"
	"strings"
)

// IgnoredNodeEnv returns the sorted, unique names of Node.js-only variables in environ
// ("NAME=VALUE" entries) that upstream reads and Tarn ignores.
func IgnoredNodeEnv(environ []string) []string {
	var names []string
	for _, kv := range environ {
		name, _, _ := strings.Cut(kv, "=")
		if isNodeOnly(name) && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

func isNodeOnly(name string) bool {
	for _, p := range []string{"NODE_OPTIONS_CSI_", "MANUAL_GC", "LOG_MEMORY_USAGE"} {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	switch name {
	case "LOG_GRPC_SESSIONS", "GRPC_IMPLEMENTATION", "NODE_ENV":
		return true
	}
	return false
}
