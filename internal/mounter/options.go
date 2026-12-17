package mounter

import "strings"

// ParseMountOptions splits a comma separated option string; an empty string yields no options.
//
// Ported from src/utils/mount.js parseMountOptions.
func ParseMountOptions(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, ",")
}

// MountOptionPresent reports whether opts contains name, either bare or as name=value.
//
// Ported from src/utils/mount.js getMountOptionPresent.
func MountOptionPresent(opts []string, name string) bool {
	_, _, present := MountOptionValue(opts, name)
	return present
}

// MountOptionValue looks up the first option called name. hasValue is false for a bare option;
// present is false when no option matches. As in the upstream split("=", 2), the value stops at
// a second '=': "x=a=b" yields "a".
//
// Ported from src/utils/mount.js getMountOptionValue.
func MountOptionValue(opts []string, name string) (value string, hasValue, present bool) {
	for _, o := range opts {
		key, rest, hasValue := strings.Cut(o, "=")
		if key != name {
			continue
		}
		value, _, _ = strings.Cut(rest, "=")
		return value, hasValue, true
	}
	return "", false, false
}
