package locking

import (
	"fmt"
	"math"
	"time"

	"github.com/Supporterino/tarn/internal/config"
	"github.com/Supporterino/tarn/internal/oplock"
)

const keyPrefix = "tarn.controller.locking."

// Settings are the tarn.controller.locking values with defaults applied.
type Settings struct {
	// Backend is auto, memory or kubernetes.
	Backend oplock.Backend
	// LeaseDuration is how long a Lease counts as held without renewal.
	LeaseDuration time.Duration
	// RenewInterval is how often a held Lease is renewed; it is shorter than LeaseDuration.
	RenewInterval time.Duration
	// MaxClockSkew widens the wall-clock judgement of a Lease seen for the first time.
	MaxClockSkew time.Duration
}

// LoadSettings reads tarn.controller.locking from cfg. A non-empty envBackend (TARN_LOCK_BACKEND)
// overrides the configured backend. A key that is absent or null counts as unset and takes its
// default (narrowest reading of "missing").
func LoadSettings(cfg *config.Config, envBackend string) (Settings, error) {
	s := Settings{Backend: oplock.BackendAuto}

	if v, ok := present(cfg, "backend"); ok {
		b, err := oplock.ParseBackend(fmt.Sprint(v))
		if err != nil {
			return Settings{}, fmt.Errorf("invalid %sbackend %q (choices: auto, memory, kubernetes)", keyPrefix, fmt.Sprint(v))
		}
		s.Backend = b
	}
	if envBackend != "" {
		b, err := oplock.ParseBackend(envBackend)
		if err != nil {
			return Settings{}, err
		}
		s.Backend = b
	}

	lease, err := seconds(cfg, "leaseDurationSeconds", 60, 1)
	if err != nil {
		return Settings{}, err
	}
	renew, err := seconds(cfg, "renewIntervalSeconds", 15, 1)
	if err != nil {
		return Settings{}, err
	}
	if renew >= lease {
		return Settings{}, fmt.Errorf("invalid %srenewIntervalSeconds \"%d\": must be below %sleaseDurationSeconds (%d)",
			keyPrefix, renew, keyPrefix, lease)
	}
	skew, err := seconds(cfg, "maxClockSkewSeconds", 10, 0)
	if err != nil {
		return Settings{}, err
	}

	s.LeaseDuration = time.Duration(lease) * time.Second
	s.RenewInterval = time.Duration(renew) * time.Second
	s.MaxClockSkew = time.Duration(skew) * time.Second
	return s, nil
}

// present returns the value of key when it is set and not null.
func present(cfg *config.Config, key string) (any, bool) {
	v, ok := cfg.Get(keyPrefix + key)
	return v, ok && v != nil
}

// seconds reads an integer number of seconds in [min, math.MaxInt32], or def when unset.
func seconds(cfg *config.Config, key string, def, min int64) (int64, error) {
	v, ok := present(cfg, key)
	if !ok {
		return def, nil
	}
	n, isInt := cfg.GetInt(keyPrefix + key)
	if !isInt || n < min || n > math.MaxInt32 {
		want := "a positive integer"
		if min == 0 {
			want = "a non-negative integer"
		}
		return 0, fmt.Errorf("invalid %s%s %q: must be %s", keyPrefix, key, fmt.Sprint(v), want)
	}
	return n, nil
}
