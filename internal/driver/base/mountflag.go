package base

import "strings"

// GetMountFlagValue returns the value of the last "flag=value" entry in flags, cut at the next
// "=" ("password=p=q" gives "p"), and whether such an entry exists.
//
// Ported from src/driver/index.js getMountFlagValue.
func GetMountFlagValue(flags []string, flag string) (string, bool) {
	for i := len(flags) - 1; i >= 0; i-- {
		if strings.HasPrefix(flags[i], flag+"=") {
			return strings.SplitN(flags[i], "=", 3)[1], true
		}
	}
	return "", false
}
