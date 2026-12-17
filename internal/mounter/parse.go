package mounter

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// MountDetails describes one mount as reported by findmnt.
type MountDetails struct {
	Source  string
	Target  string
	FsType  string
	Label   string
	Options string
	// Avail, Size and Used are byte counts; zero when findmnt was not asked for them.
	Avail int64
	Size  int64
	Used  int64
}

// byteCount decodes a findmnt byte count, which is a JSON number (util-linux 2.37 and newer),
// a numeric string (older versions) or null.
type byteCount int64

func (b *byteCount) UnmarshalJSON(data []byte) error {
	s := strings.Trim(strings.TrimSpace(string(data)), `"`)
	if s == "" || s == "null" {
		*b = 0
		return nil
	}
	if n, err := strconv.ParseInt(s, 10, 64); err == nil {
		*b = byteCount(n)
		return nil
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return fmt.Errorf("invalid byte count %s", data)
	}
	*b = byteCount(f)
	return nil
}

type findmntNode struct {
	Source   string        `json:"source"`
	Target   string        `json:"target"`
	FsType   string        `json:"fstype"`
	Label    string        `json:"label"` // null decodes to ""
	Options  string        `json:"options"`
	Avail    byteCount     `json:"avail"`
	Size     byteCount     `json:"size"`
	Used     byteCount     `json:"used"`
	Children []findmntNode `json:"children"`
}

// ParseFindmnt decodes the output of findmnt -J. Nested children are flattened depth-first:
// a mount comes before its children, which come before its next sibling.
func ParseFindmnt(data []byte) ([]MountDetails, error) {
	var doc struct {
		Filesystems []findmntNode `json:"filesystems"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("parse findmnt output: %w", err)
	}
	var out []MountDetails
	var walk func(nodes []findmntNode)
	walk = func(nodes []findmntNode) {
		for _, n := range nodes {
			out = append(out, MountDetails{
				Source: n.Source, Target: n.Target, FsType: n.FsType, Label: n.Label,
				Options: n.Options, Avail: int64(n.Avail), Size: int64(n.Size), Used: int64(n.Used),
			})
			walk(n.Children)
		}
	}
	walk(doc.Filesystems)
	return out, nil
}
