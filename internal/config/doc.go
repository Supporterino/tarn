// Package config loads the driver YAML file, applies ${VAR} expansion and JSON coercion of
// string values, and exposes typed driver sections plus dotted-path access to the raw tree.
//
// Ported from democratic-csi (reference/democratic-csi):
//   - bin/democratic-csi (config parsing, traverse/expandenv)
//   - src/utils/general.js (expandenv)
//
// Status: implemented in request 01.
package config
