package config

import (
	"fmt"
	"strings"
)

// Clone returns a copy of c with the same path and a deep copy of the tree, so changes to
// either are not visible in the other.
//
// Ported from src/driver/index.js getMergedDriverOptions: upstream's Object.assign is shallow, so
// its _.set leaks into the shared options.zfs. Overlays are applied to a Clone instead.
func (c *Config) Clone() *Config {
	return &Config{tree: cloneMap(c.tree), path: c.path, real: c.real}
}

// Set stores v at the dotted path like lodash _.set for map segments only. A missing or non-map
// intermediate value is replaced by a new map; a nil v is stored as a present null. A path
// containing "[" returns an error and changes nothing.
//
// Set mutates c, so call it only on a Clone the caller owns: it is not safe concurrently with
// readers of the same Config.
//
// shortcut: index segments (a[0].b) are rejected, upgrade when an overlay needs to write into a list.
func (c *Config) Set(path string, v any) error {
	if strings.Contains(path, "[") {
		return fmt.Errorf("config: set %q: index paths are not supported", path)
	}
	if c.tree == nil {
		c.tree = map[string]any{}
	}
	segs := strings.Split(path, ".")
	cur := c.tree
	for _, seg := range segs[:len(segs)-1] {
		next, ok := cur[seg].(map[string]any)
		if !ok {
			next = map[string]any{}
			cur[seg] = next
		}
		cur = next
	}
	cur[segs[len(segs)-1]] = v
	return nil
}

func cloneMap(m map[string]any) map[string]any {
	if m == nil {
		return nil
	}
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = cloneValue(v)
	}
	return out
}

func cloneValue(v any) any {
	switch n := v.(type) {
	case map[string]any:
		return cloneMap(n)
	case []any:
		if n == nil {
			return n
		}
		out := make([]any, len(n))
		for i, e := range n {
			out[i] = cloneValue(e)
		}
		return out
	default:
		return v
	}
}
