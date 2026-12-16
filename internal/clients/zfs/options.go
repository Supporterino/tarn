package zfs

import (
	"fmt"
	"time"

	"github.com/Supporterino/tarn/internal/config"
)

// Defaults applied by the client when an option is left empty or zero.
const (
	DefaultZFSPath    = "/sbin/zfs"
	DefaultZpoolPath  = "/sbin/zpool"
	DefaultSudoPath   = "/usr/bin/sudo"
	DefaultChrootPath = "/usr/sbin/chroot"
	DefaultTimeout    = 10 * time.Minute
)

// Paths holds the program paths; an empty field means the default.
type Paths struct{ ZFS, Zpool, Sudo, Chroot string }

// Options configures the client.
type Options struct {
	Paths      Paths
	Sudo       bool
	Chroot     string
	Timeout    time.Duration // 0 means DefaultTimeout, negative means none
	Idempotent bool
}

// withDefaults fills empty paths and a zero Timeout.
func (o Options) withDefaults() Options {
	for p, d := range map[*string]string{
		&o.Paths.ZFS: DefaultZFSPath, &o.Paths.Zpool: DefaultZpoolPath,
		&o.Paths.Sudo: DefaultSudoPath, &o.Paths.Chroot: DefaultChrootPath,
	} {
		if *p == "" {
			*p = d
		}
	}
	if o.Timeout == 0 {
		o.Timeout = DefaultTimeout
	}
	return o
}

// OptionsFromConfig reads zfs.cli.sudoEnabled, zfs.cli.paths.{zfs,zpool,sudo,chroot} and
// zfs.chroot from the driver config on top of defaults. Missing keys keep defaults; a key of the
// wrong type is an error naming it. Ported from the option assembly in
// src/driver/controller-zfs-generic/index.js and src/driver/freenas/ssh.js.
func OptionsFromConfig(cfg *config.Config, defaults Options) (Options, error) {
	o := defaults
	zfsValue, found := cfg.Get("zfs")
	zfsNode, ok := section(zfsValue, found)
	if !ok {
		return defaults, typeErr("zfs", "a mapping", zfsValue)
	}
	cli, ok := section(zfsNode["cli"], true)
	if !ok {
		return defaults, typeErr("zfs.cli", "a mapping", zfsNode["cli"])
	}
	if v, ok := cli["sudoEnabled"]; ok && v != nil {
		b, isBool := v.(bool)
		if !isBool {
			return defaults, typeErr("zfs.cli.sudoEnabled", "a bool", v)
		}
		o.Sudo = b
	}
	paths, ok := section(cli["paths"], true)
	if !ok {
		return defaults, typeErr("zfs.cli.paths", "a mapping", cli["paths"])
	}
	for _, f := range []struct {
		key string
		dst *string
	}{{"zfs", &o.Paths.ZFS}, {"zpool", &o.Paths.Zpool}, {"sudo", &o.Paths.Sudo}, {"chroot", &o.Paths.Chroot}} {
		if err := setString(paths, f.key, "zfs.cli.paths.", f.dst); err != nil {
			return defaults, err
		}
	}
	if err := setString(zfsNode, "chroot", "zfs.", &o.Chroot); err != nil {
		return defaults, err
	}
	return o, nil
}

// section returns v as a mapping; ok is false when v is neither a mapping nor nil. A nil map
// (absent or null) reads as empty and is safe to index.
func section(v any, found bool) (m map[string]any, ok bool) {
	if !found || v == nil {
		return nil, true
	}
	m, ok = v.(map[string]any)
	return m, ok
}

// typeErr builds `zfs: config key "<key>" must be <want>, got <type>`.
func typeErr(key, want string, got any) error {
	return fmt.Errorf("zfs: config key %q must be %s, got %s", key, want, kind(got))
}

func kind(v any) string {
	switch v.(type) {
	case string:
		return "string"
	case bool:
		return "bool"
	case int64, float64:
		return "number"
	case []any:
		return "list"
	case map[string]any:
		return "mapping"
	}
	return fmt.Sprintf("%T", v)
}

// setString overrides *dst with m[key] when it is a non-empty string.
func setString(m map[string]any, key, prefix string, dst *string) error {
	v, ok := m[key]
	if !ok || v == nil {
		return nil
	}
	s, isStr := v.(string)
	if !isStr {
		return typeErr(prefix+key, "a string", v)
	}
	if s != "" {
		*dst = s
	}
	return nil
}
