package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// envRef matches upstream's expandenv pattern (src/utils/general.js).
var envRef = regexp.MustCompile(`\$\{?[a-zA-Z_]+[a-zA-Z0-9_]*\}?`)

// expandenv replaces every variable reference in s with its value from getenv, or "" when unset.
//
// Ported from src/utils/general.js expandenv: the name is the match with every character outside
// [A-Za-z0-9_] removed, so "$HOST}" and "${HOST" both expand.
func expandenv(s string, getenv func(string) string) string {
	return envRef.ReplaceAllStringFunc(s, func(m string) string {
		return getenv(strings.Map(func(r rune) rune {
			if r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' {
				return r
			}
			return -1
		}, m))
	})
}

// coerce reports the JSON.parse of s. The Go decoder matches ECMAScript here: surrounding JSON
// whitespace is allowed, trailing data, leading zeros and the empty string are rejected.
func coerce(s string) (any, bool) {
	dec := json.NewDecoder(strings.NewReader(s))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, false
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, false // trailing data
	}
	return v, true
}

// normalise rebuilds v as the raw-tree types: map[string]any, []any, string, bool, int64,
// float64 and nil. With expand set, strings are expanded and JSON-coerced; the coerced value is
// normalised too, and when it is an object or array its children are expanded and coerced in turn:
// upstream's traverse().forEach with this.update(v) (no stopHere) walks the replaced node's children.
func normalise(v any, getenv func(string) string, expand bool) any {
	switch v := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(v))
		for k, e := range v {
			out[k] = normalise(e, getenv, expand)
		}
		return out
	case map[any]any:
		out := make(map[string]any, len(v))
		for k, e := range v {
			out[jsString(k)] = normalise(e, getenv, expand)
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, e := range v {
			out[i] = normalise(e, getenv, expand)
		}
		return out
	case string:
		if !expand {
			return v
		}
		s := expandenv(v, getenv)
		if parsed, ok := coerce(s); ok {
			switch parsed.(type) {
			case map[string]any, []any:
				return normalise(parsed, getenv, true)
			}
			return normalise(parsed, getenv, false)
		}
		return s
	case int:
		return int64(v)
	case int8:
		return int64(v)
	case int16:
		return int64(v)
	case int32:
		return int64(v)
	case uint:
		return fromUint(uint64(v))
	case uint8:
		return int64(v)
	case uint16:
		return int64(v)
	case uint32:
		return int64(v)
	case uint64:
		return fromUint(v)
	case float32:
		return fromFloat(float64(v))
	case float64:
		return fromFloat(v)
	case json.Number:
		if i, err := strconv.ParseInt(string(v), 10, 64); err == nil {
			return i
		}
		f, err := strconv.ParseFloat(string(v), 64)
		if err != nil && !math.IsInf(f, 0) {
			return string(v)
		}
		return fromFloat(f)
	default:
		return v
	}
}

func fromUint(u uint64) any {
	if u > math.MaxInt64 {
		return float64(u)
	}
	return int64(u)
}

// fromFloat returns f as int64 when it is integral and in range, else as float64.
func fromFloat(f float64) any {
	if f == math.Trunc(f) && f >= -(1<<63) && f < 1<<63 {
		return int64(f)
	}
	return f
}

// jsString formats a YAML map key the way JavaScript stringifies an object key.
func jsString(k any) string {
	switch k := k.(type) {
	case nil:
		return "null"
	case string:
		return k
	case float64:
		return strconv.FormatFloat(k, 'f', -1, 64)
	default:
		return fmt.Sprint(k)
	}
}
