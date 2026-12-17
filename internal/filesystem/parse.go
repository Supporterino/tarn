package filesystem

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// BlockDevice is one entry of the lsblk JSON tree. Strings lsblk reports as null are "".
type BlockDevice struct {
	Name     string
	KName    string
	Path     string
	MajMin   string
	PKName   string
	Type     string
	Tran     string
	FsType   string
	PtType   string
	Size     int64 // bytes (lsblk -b)
	Children []BlockDevice
}

// InodeInfo is the inode usage of one mounted filesystem as reported by df -i.
type InodeInfo struct {
	Device      string
	MountPath   string
	InodesTotal int64
	InodesUsed  int64
	InodesFree  int64
}

// XfsInfo is the subset of xfs_info output the driver needs to grow and report an XFS filesystem.
type XfsInfo struct {
	Device     string
	InodeSize  int64
	AgCount    int64
	AgSize     int64
	SectorSize int64
	BlockSize  int64
	DataBlocks int64
	LogBlocks  int64
}

// lsblkDevice mirrors BlockDevice with the JSON shapes lsblk produces.
type lsblkDevice struct {
	Name     string        `json:"name"`
	KName    string        `json:"kname"`
	Path     string        `json:"path"`
	MajMin   string        `json:"maj:min"`
	PKName   string        `json:"pkname"`
	Type     string        `json:"type"`
	Tran     string        `json:"tran"`
	FsType   string        `json:"fstype"`
	PtType   string        `json:"pttype"`
	Size     jsonInt64     `json:"size"`
	Children []lsblkDevice `json:"children"`
}

// jsonInt64 decodes a JSON number, a quoted decimal string (util-linux before 2.37 with -b) or
// null (0).
type jsonInt64 int64

// UnmarshalJSON implements [json.Unmarshaler].
func (n *jsonInt64) UnmarshalJSON(b []byte) error {
	s := strings.TrimSpace(string(b))
	if s == "null" {
		*n = 0
		return nil
	}
	s = strings.TrimSuffix(strings.TrimPrefix(s, `"`), `"`)
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return fmt.Errorf("size %q is not a decimal integer", s)
	}
	*n = jsonInt64(v)
	return nil
}

func (d lsblkDevice) blockDevice() BlockDevice {
	bd := BlockDevice{
		Name: d.Name, KName: d.KName, Path: d.Path, MajMin: d.MajMin, PKName: d.PKName,
		Type: d.Type, Tran: d.Tran, FsType: d.FsType, PtType: d.PtType, Size: int64(d.Size),
	}
	for _, c := range d.Children {
		bd.Children = append(bd.Children, c.blockDevice())
	}
	return bd
}

// ParseLsblk decodes the output of lsblk -J (with or without -l) into its top-level devices.
//
// Ported from src/utils/filesystem.js getAllBlockDevices and getBlockDevice
// (JSON.parse(stdout).blockdevices).
func ParseLsblk(data []byte) ([]BlockDevice, error) {
	var out struct {
		BlockDevices []lsblkDevice `json:"blockdevices"`
	}
	// lsblk -O passes label, model and serial bytes through raw; JSON.parse accepts them.
	if err := json.Unmarshal(data, &out, jsontext.AllowInvalidUTF8(true)); err != nil {
		return nil, fmt.Errorf("filesystem: parse lsblk output: %w", err)
	}
	var devs []BlockDevice
	for _, d := range out.BlockDevices {
		devs = append(devs, d.blockDevice())
	}
	return devs, nil
}

// ParseBlkidExport parses blkid -p -o export output into a map with lowercased keys. The value
// is the text between the first and the second '=' of a line (upstream's split("=")[1]), so a
// value that itself contains '=' is cut. A line without '=' gets the value "" (upstream stores
// undefined). Empty lines are skipped.
//
// Ported from src/utils/filesystem.js getDeviceFilesystemInfo.
func ParseBlkidExport(data []byte) map[string]string {
	props := make(map[string]string)
	for line := range strings.SplitSeq(strings.TrimSpace(string(data)), "\n") {
		if line == "" {
			continue
		}
		fields := strings.Split(line, "=")
		value := ""
		if len(fields) > 1 {
			value = fields[1]
		}
		props[strings.ToLower(fields[0])] = value
	}
	return props
}

// dfRuns matches the runs of two or more whitespace characters upstream collapses.
var dfRuns = regexp.MustCompile(`\s\s+`)

// ParseDfInodes parses df -i output for one path: the second line holds device, inode counts
// and mount path. A count that is not a number (df prints "-" for filesystems without inodes) is
// 0; upstream's parseInt gives NaN there, and would accept a numeric prefix ("123abc"), which
// real df output never produces.
//
// Ported from src/utils/filesystem.js getInodeInfo.
func ParseDfInodes(data []byte) (InodeInfo, error) {
	lines := strings.Split(string(data), "\n")
	// A blank second line is an error too: upstream would return an all-NaN record.
	if len(lines) < 2 || strings.TrimSpace(lines[1]) == "" {
		return InodeInfo{}, errors.New("filesystem: parse df output: missing filesystem line")
	}
	parts := strings.Split(dfRuns.ReplaceAllString(lines[1], " "), " ")
	field := func(i int) string {
		if i < len(parts) {
			return parts[i]
		}
		return ""
	}
	count := func(i int) int64 {
		n, err := strconv.ParseInt(field(i), 10, 64)
		if err != nil {
			return 0
		}
		return n
	}
	return InodeInfo{
		Device:      field(0),
		InodesTotal: count(1),
		InodesUsed:  count(2),
		InodesFree:  count(3),
		MountPath:   field(5),
	}, nil
}

// ParseXfsInfo parses xfs_info output. Lines are "section =value key=value ..." and continuation
// lines with an empty section name belong to the previous section. The data section must have
// bsize and blocks; every other field stays 0 when absent. Any present field that is not a
// decimal integer is an error.
//
// Tarn addition (questions.md); no upstream counterpart.
func ParseXfsInfo(data []byte) (XfsInfo, error) {
	vals := make(map[string]map[string]string) // section -> key -> value
	var info XfsInfo
	section := ""
	for line := range strings.SplitSeq(string(data), "\n") {
		name, rest, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		if name = strings.TrimSpace(name); name != "" {
			section = name
		}
		if section == "" {
			continue
		}
		tokens := strings.Fields(rest)
		if name == "meta-data" && len(tokens) > 0 && !strings.Contains(tokens[0], "=") {
			info.Device = tokens[0]
		}
		for _, tok := range tokens {
			k, v, ok := strings.Cut(tok, "=")
			if !ok {
				continue
			}
			if vals[section] == nil {
				vals[section] = make(map[string]string)
			}
			vals[section][k] = strings.TrimSuffix(v, ",")
		}
	}

	var err error
	field := func(dst *int64, section, key string, required bool) {
		if err != nil {
			return
		}
		v, ok := vals[section][key]
		if !ok {
			if required {
				err = fmt.Errorf("filesystem: parse xfs_info output: missing %s %s", section, key)
			}
			return
		}
		n, perr := strconv.ParseInt(v, 10, 64)
		if perr != nil {
			err = fmt.Errorf("filesystem: parse xfs_info output: %s %s=%q is not a decimal integer", section, key, v)
			return
		}
		*dst = n
	}
	field(&info.BlockSize, "data", "bsize", true)
	field(&info.DataBlocks, "data", "blocks", true)
	field(&info.InodeSize, "meta-data", "isize", false)
	field(&info.AgCount, "meta-data", "agcount", false)
	field(&info.AgSize, "meta-data", "agsize", false)
	field(&info.SectorSize, "meta-data", "sectsz", false)
	field(&info.LogBlocks, "log", "blocks", false)
	if err != nil {
		return XfsInfo{}, err
	}
	return info, nil
}
