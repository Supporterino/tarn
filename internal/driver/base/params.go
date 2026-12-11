package base

import "strings"

const paramBaseKey = "democratic-csi.org"

// NormalizedParameters returns a copy of params with the democratic-csi.org/ prefixes resolved.
// Empty driver and instanceID default to the configured ones; one that is still empty disables
// its prefix. Precedence, lowest to highest: unprefixed key, democratic-csi.org/<key>,
// democratic-csi.org/<driver>/<key>, democratic-csi.org/<instance_id>/<key>. Prefixed source keys
// are dropped, and a key under the instance or driver prefix also leaves "<instance>/<key>" or
// "<driver>/<key>" behind, as upstream does. params is never modified.
//
// Ported from src/driver/index.js getNormalizedParameters. Upstream's result depends on map
// iteration order when prefixes overlap; this one is deterministic.
func (b *Base) NormalizedParameters(params map[string]string, driver, instanceID string) map[string]string {
	if driver == "" {
		driver = b.cfg.Driver()
	}
	if instanceID == "" {
		instanceID = b.cfg.InstanceID()
	}
	type prefix struct {
		p    string
		tier int
	}
	var prefixes []prefix
	if instanceID != "" {
		prefixes = append(prefixes, prefix{paramBaseKey + "/" + instanceID + "/", 3})
	}
	if driver != "" {
		prefixes = append(prefixes, prefix{paramBaseKey + "/" + driver + "/", 2})
	}
	prefixes = append(prefixes, prefix{paramBaseKey + "/", 1})

	out := make(map[string]string, len(params))
	tiers := make(map[string]int, len(params))
	for k, v := range params {
		if !strings.HasPrefix(k, paramBaseKey+"/") {
			out[k] = v
		}
	}
	for k, v := range params {
		for _, p := range prefixes {
			suffix, ok := strings.CutPrefix(k, p.p)
			if !ok {
				continue
			}
			if t, seen := tiers[suffix]; !seen || p.tier >= t {
				out[suffix] = v
				tiers[suffix] = p.tier
			}
		}
	}
	return out
}

// NormalizedParameterValue returns the normalised value of key and whether it is present.
//
// Ported from src/driver/index.js getNormalizedParameterValue.
func (b *Base) NormalizedParameterValue(params map[string]string, key, driver, instanceID string) (string, bool) {
	v, ok := b.NormalizedParameters(params, driver, instanceID)[key]
	return v, ok
}
