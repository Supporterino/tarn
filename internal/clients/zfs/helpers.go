package zfs

import (
	"fmt"
	"strings"
)

// DefaultZFSListProperties returns a fresh slice of the properties "zfs list" asks for by default.
// Ported from src/utils/zfs.js DEFAULT_ZFS_LIST_PROPERTIES.
func DefaultZFSListProperties() []string {
	return []string{"name", "used", "avail", "refer", "type", "mountpoint"}
}

// DefaultZpoolListProperties returns a fresh slice of the properties "zpool list" asks for by
// default. Ported from src/utils/zfs.js DEFAULT_ZPOOL_LIST_PROPERTIES.
func DefaultZpoolListProperties() []string {
	return []string{"name", "size", "allocated", "free", "cap", "health", "altroot"}
}

// ErrorString returns "" for a nil error, else err.Error(). Ported from src/utils/zfs.js zfsErrorStr.
func ErrorString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// IsSnapshot reports whether name names a snapshot (contains "@").
func IsSnapshot(name string) bool { return strings.Contains(name, "@") }

// ExtractSnapshotName returns the part after the first "@", or name itself when there is none
// (upstream's substring(indexOf("@")+1) with indexOf -1).
func ExtractSnapshotName(name string) string {
	_, after, ok := strings.Cut(name, "@")
	if !ok {
		return name
	}
	return after
}

// ExtractDatasetName returns the part before the first "@", or name itself when there is none.
func ExtractDatasetName(name string) string {
	before, _, _ := strings.Cut(name, "@")
	return before
}

// ExtractPool returns the first "/" component of name.
func ExtractPool(name string) string {
	before, _, _ := strings.Cut(name, "/")
	return before
}

// ExtractParentDatasetName drops the last "/" component of name, "" when it has none.
func ExtractParentDatasetName(name string) string {
	i := strings.LastIndex(name, "/")
	if i < 0 {
		return ""
	}
	return name[:i]
}

// ExtractLeafName returns the last "/" component of name.
func ExtractLeafName(name string) string {
	return name[strings.LastIndex(name, "/")+1:]
}

// IsUserProperty reports whether name is a ZFS user property (contains ":").
func IsUserProperty(name string) bool { return strings.Contains(name, ":") }

// GenerateZvolSize rounds capacity to the nearest multiple of the volume block size, never
// below capacity. Ported from src/utils/zfs.js helpers.generateZvolSize; an unknown block size
// is an error (upstream computed NaN).
func GenerateZvolSize(capacity int64, blocksize string) (int64, error) {
	var bs int64
	switch strings.ToLower(blocksize) {
	case "512":
		bs = 512
	case "1024", "1k":
		bs = 1024
	case "2048", "2k":
		bs = 2048
	case "4096", "4k":
		bs = 4096
	case "8192", "8k":
		bs = 8192
	case "16384", "16k":
		bs = 16384
	case "32768", "32k":
		bs = 32768
	case "65536", "64k":
		bs = 65536
	case "131072", "128k":
		bs = 131072
	default:
		return 0, fmt.Errorf("zfs: invalid volume block size %q", blocksize)
	}
	q, r := capacity/bs, capacity%bs
	if 2*r >= bs { // Math.round rounds half up
		q++
	}
	res := q * bs
	if res < capacity {
		res += bs
	}
	return res, nil
}
