package config

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var indexRef = regexp.MustCompile(`\[(\d+)\]`)

// Get looks up path like lodash _.get: segments split on ".", "[N]" and plain N index a
// sequence, and a path that is itself a top-level key is used as is. It reports false for a
// missing key, an out-of-range index or traversal through a scalar; a present null is (nil, true).
//
// shortcut: quoted bracket keys (a["b"]) are not supported, upgrade when a config reader needs them.
func (c *Config) Get(path string) (any, bool) {
	if v, ok := c.tree[path]; ok {
		return v, true
	}
	if !strings.ContainsAny(path, ".[") {
		return nil, false
	}
	var cur any = c.tree
	for _, seg := range strings.Split(indexRef.ReplaceAllString(path, ".$1"), ".") {
		switch n := cur.(type) {
		case map[string]any:
			v, ok := n[seg]
			if !ok {
				return nil, false
			}
			cur = v
		case []any:
			i, err := strconv.Atoi(seg)
			if err != nil || i < 0 || i >= len(n) {
				return nil, false
			}
			cur = n[i]
		default:
			return nil, false
		}
	}
	return cur, true
}

// GetString returns the string at path, or "", false when it is missing or not a string.
func (c *Config) GetString(path string) (string, bool) {
	s, ok := c.value(path).(string)
	return s, ok
}

// GetBool returns the bool at path, or false, false when it is missing or not a bool.
func (c *Config) GetBool(path string) (bool, bool) {
	b, ok := c.value(path).(bool)
	return b, ok
}

// GetInt returns the integer at path, accepting int64 and integral float64 values, or 0, false
// otherwise.
func (c *Config) GetInt(path string) (int64, bool) {
	switch n := c.value(path).(type) {
	case int64:
		return n, true
	case float64:
		if f, ok := fromFloat(n).(int64); ok {
			return f, true
		}
	}
	return 0, false
}

func (c *Config) value(path string) any {
	v, _ := c.Get(path)
	return v
}

// Decode decodes the subtree at path into into with encoding/json field semantics (json tags,
// unknown fields ignored). A missing path leaves into unchanged and returns nil.
func (c *Config) Decode(path string, into any) error {
	v, ok := c.Get(path)
	if !ok {
		return nil
	}
	data, err := json.Marshal(v)
	if err == nil {
		err = json.Unmarshal(data, into)
	}
	if err != nil {
		return fmt.Errorf("config: decoding %q: %w", path, err)
	}
	return nil
}
