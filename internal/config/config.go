package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"go.yaml.in/yaml/v4"
)

// Config is a loaded driver configuration: the raw tree after ${VAR} expansion and JSON
// coercion of every string value. A Config is immutable after Load and safe for concurrent use.
type Config struct {
	tree map[string]any
	path string // the path given to Load
	real string // path with symlinks resolved, or path when resolution failed
}

// Load reads the driver YAML file at path and applies upstream's string handling: every string
// value at any depth goes through expandenv (variables served by getenv, never os.Getenv) and
// then JSON coercion. Map keys and non-string scalars are not touched.
//
// Ported from bin/democratic-csi (yaml.load, realpathSync, traverse + expandenv + JSON.parse).
// Every failure carries the prefix "failed parsing config file: <path>".
func Load(path string, getenv func(string) string) (*Config, error) {
	data, err := os.ReadFile(path) //nolint:gosec // G304: the driver config path is supplied by the operator
	if err != nil {
		return nil, fmt.Errorf("failed parsing config file: %s: %w", path, err)
	}
	var raw any
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("failed parsing config file: %s: %w", path, err)
	}
	tree, ok := normalise(raw, getenv, true).(map[string]any)
	if !ok {
		return nil, errors.New("failed parsing config file: " + path + ": the document is empty or not a mapping")
	}

	real, err := filepath.EvalSymlinks(path)
	if err == nil {
		real, err = filepath.Abs(real)
	}
	if err != nil {
		real = path // upstream: realpath failure falls back to the given path
	}
	return &Config{tree: tree, path: path, real: real}, nil
}

// Path returns the config file path with symlinks resolved, or the path given to [Load] when
// resolution failed.
func (c *Config) Path() string { return c.real }

// Driver returns the top-level "driver" string, or "" when it is missing or not a string.
func (c *Config) Driver() string {
	s, _ := c.GetString("driver")
	return s
}

// InstanceID returns the top-level "instance_id" formatted like JavaScript String(), or ""
// when it is missing or null.
func (c *Config) InstanceID() string {
	v, _ := c.Get("instance_id")
	switch v := v.(type) {
	case string:
		return v
	case int64:
		return strconv.FormatInt(v, 10)
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(v)
	default:
		return ""
	}
}
