package cli

import "strings"

// expandCSIMode rewrites the yargs array form "--csi-mode a b" into "--csi-mode=a --csi-mode=b".
// Values stop at the next argument starting with "-"; "--" and everything after it is left alone.
func expandCSIMode(args []string) []string {
	out := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		switch a := args[i]; a {
		case "--":
			return append(out, args[i:]...)
		case "--" + flagCSIMode:
			if i+1 >= len(args) || strings.HasPrefix(args[i+1], "-") {
				out = append(out, a) // let pflag report the missing value
				continue
			}
			for i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
				i++
				out = append(out, "--"+flagCSIMode+"="+args[i])
			}
		default:
			out = append(out, a)
		}
	}
	return out
}
