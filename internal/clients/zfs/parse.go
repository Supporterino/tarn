package zfs

import (
	"slices"
	"strings"
)

// ListResult is the parsed output of `zfs list -Hp` / `zpool list -Hp`.
// Ported from src/utils/zfs.js parseTabSeperatedTable and listTableToPropertyList.
type ListResult struct {
	Properties []string           // the -o columns, in order
	Rows       [][]string         // one []string per output line
	Indexed    []map[string]Value // Indexed[i][Properties[j]] = Rows[i][j], "" when the row has no column j
}

// Property is one `zfs get -Hp -o name,property,value,received,source` field set.
type Property struct {
	Value, Received Value
	Source          string
}

// ParseTable parses tab-separated tool output: the whole output is trimmed, split on "\n",
// empty lines are skipped and each line is split on "\t" and indexed by props. Fields are not
// trimmed. Ported from src/utils/zfs.js parseTabSeperatedTable and listTableToPropertyList.
func ParseTable(stdout string, props []string) ListResult {
	res := ListResult{Properties: slices.Clone(props)}
	stdout = strings.TrimSpace(stdout)
	if stdout == "" {
		return res
	}
	for _, line := range strings.Split(stdout, "\n") {
		if line == "" {
			continue
		}
		row := strings.Split(line, "\t")
		idx := make(map[string]Value, len(props))
		for j, p := range props {
			if j < len(row) {
				idx[p] = Value(row[j])
			} else {
				idx[p] = ""
			}
		}
		res.Rows = append(res.Rows, row)
		res.Indexed = append(res.Indexed, idx)
	}
	return res
}

// ParsePropertyList parses `zfs get -Hp -o name,property,value,received,source` output into
// dataset → property → [Property]. Missing fields are "". Lines with fewer than two fields are
// skipped. Ported from src/utils/zfs.js parsePropertyList.
func ParsePropertyList(stdout string) map[string]map[string]Property {
	res := map[string]map[string]Property{}
	stdout = strings.TrimSpace(stdout)
	if stdout == "" {
		return res
	}
	for _, line := range strings.Split(stdout, "\n") {
		if line == "" {
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) < 2 {
			continue
		}
		field := func(i int) string {
			if i < len(f) {
				return f[i]
			}
			return ""
		}
		if res[f[0]] == nil {
			res[f[0]] = map[string]Property{}
		}
		res[f[0]][f[1]] = Property{Value: Value(field(2)), Received: Value(field(3)), Source: field(4)}
	}
	return res
}
