package sshexec

import (
	"fmt"
	"log/slog"
	"math"
	"strconv"
	"time"

	"github.com/Supporterino/tarn/internal/config"
)

const (
	defaultPort              = 22
	defaultKeepaliveInterval = 10 * time.Second
	defaultReadyTimeout      = 20 * time.Second

	redacted = "redacted"
)

// Options is the ssh connection configuration, decoded from the driver config's sshConnection
// section by [DecodeOptions]. Secret fields are redacted by String, GoString and LogValue, so
// formatting or logging an Options never reveals them.
//
// Ported from src/utils/zfs_ssh_exec_client.js SshClient constructor (ssh2 connect options).
type Options struct {
	// Host is the server to connect to (sshConnection.host).
	Host string
	// Port is the ssh port (sshConnection.port). Default 22.
	Port int
	// Username is the login name (sshConnection.username).
	Username string
	// Password is the login password (sshConnection.password). Secret.
	Password string
	// PrivateKey is a PEM private key in OpenSSH, PKCS#1 or PKCS#8 form
	// (sshConnection.privateKey). Secret. Tried before Password.
	PrivateKey string
	// Passphrase decrypts PrivateKey (sshConnection.passphrase). Secret.
	Passphrase string
	// KeepaliveInterval is the time between keep-alive probes (sshConnection.keepaliveInterval,
	// in milliseconds). Default 10s when the key is absent; 0 disables keep-alives.
	KeepaliveInterval time.Duration
	// ReadyTimeout bounds the connection handshake (sshConnection.readyTimeout, in
	// milliseconds). Default 20s; 0 sets no extra deadline.
	ReadyTimeout time.Duration
	// HostKey is the expected server host key as an authorized_keys line
	// (sshConnection.hostKey). Tarn-only (ADR 0018); exclusive with KnownHostsFile. When neither
	// is set, any host key is accepted, as upstream does.
	HostKey string
	// KnownHostsFile is an OpenSSH known_hosts file path (sshConnection.knownHostsFile).
	// Tarn-only (ADR 0018); exclusive with HostKey.
	KnownHostsFile string
}

// OptionError reports an invalid sshConnection setting. It names the key, never the value.
type OptionError struct {
	// Key is the full config key, for example "sshConnection.port".
	Key string
	// Problem says what is wrong with the value.
	Problem string
}

// Error implements error.
func (e *OptionError) Error() string { return e.Key + ": " + e.Problem }

// DecodeOptions reads the sshConnection section of cfg. A missing section yields the defaults
// (New reports the empty host); unknown keys are ignored. Secret values never appear in errors.
func DecodeOptions(cfg *config.Config) (Options, error) {
	o := Options{Port: defaultPort, KeepaliveInterval: defaultKeepaliveInterval, ReadyTimeout: defaultReadyTimeout}
	raw, ok := cfg.Get("sshConnection")
	if !ok || raw == nil {
		return o, nil
	}
	m, ok := raw.(map[string]any)
	if !ok {
		return Options{}, &OptionError{Key: "sshConnection", Problem: "expected a mapping, got " + typeName(raw)}
	}

	for _, f := range []struct {
		key string
		dst *string
	}{
		{"host", &o.Host}, {"username", &o.Username}, {"password", &o.Password},
		{"privateKey", &o.PrivateKey}, {"passphrase", &o.Passphrase},
		{"hostKey", &o.HostKey}, {"knownHostsFile", &o.KnownHostsFile},
	} {
		s, err := stringOption(m, f.key)
		if err != nil {
			return Options{}, err
		}
		*f.dst = s
	}

	if v := m["port"]; v != nil {
		f, isNum := number(v)
		if !isNum || f != math.Trunc(f) || f < 1 || f > 65535 {
			return Options{}, &OptionError{Key: "sshConnection.port", Problem: "expected an integer between 1 and 65535"}
		}
		o.Port = int(f)
	}

	// Upstream checks hasOwnProperty: an absent key gets the default, a present null or
	// non-positive value disables keep-alives (ssh2 ignores non-positive intervals).
	if v, present := m["keepaliveInterval"]; present {
		if v == nil {
			o.KeepaliveInterval = 0
		} else {
			f, isNum := number(v)
			if !isNum {
				return Options{}, &OptionError{Key: "sshConnection.keepaliveInterval", Problem: "expected a number of milliseconds, got " + typeName(v)}
			}
			o.KeepaliveInterval = millis(f)
		}
	}

	if v := m["readyTimeout"]; v != nil {
		f, isNum := number(v)
		if !isNum {
			return Options{}, &OptionError{Key: "sshConnection.readyTimeout", Problem: "expected a number of milliseconds, got " + typeName(v)}
		}
		// ssh2 falls back to its default for an invalid (negative) value.
		if f >= 0 {
			o.ReadyTimeout = millis(f)
		}
	}
	return o, nil
}

// stringOption reads key as text: strings as is, numbers as JavaScript String() would print
// them (the config loader turns "123456" into a number), null as "".
func stringOption(m map[string]any, key string) (string, error) {
	switch v := m[key].(type) {
	case nil:
		return "", nil
	case string:
		return v, nil
	case int64:
		return strconv.FormatInt(v, 10), nil
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64), nil
	default:
		return "", &OptionError{Key: "sshConnection." + key, Problem: "expected a string or number, got " + typeName(v)}
	}
}

func number(v any) (float64, bool) {
	switch n := v.(type) {
	case int64:
		return float64(n), true
	case float64:
		return n, true
	}
	return 0, false
}

// millis converts milliseconds to a Duration; non-positive values give 0 and huge ones saturate.
func millis(ms float64) time.Duration {
	if ms <= 0 {
		return 0
	}
	if ms >= float64(math.MaxInt64/int64(time.Millisecond)) {
		return time.Duration(math.MaxInt64)
	}
	return time.Duration(ms * float64(time.Millisecond))
}

// typeName names the kind of a config value without revealing it.
func typeName(v any) string {
	switch v.(type) {
	case string:
		return "string"
	case bool:
		return "bool"
	case int64, float64:
		return "number"
	case map[string]any:
		return "mapping"
	case []any:
		return "list"
	case nil:
		return "null"
	}
	return fmt.Sprintf("%T", v)
}

func mask(s string) string {
	if s == "" {
		return ""
	}
	return redacted
}

// String formats the options with secrets redacted. It also serves %v and %+v.
func (o Options) String() string {
	return fmt.Sprintf("host=%q port=%d username=%q password=%q privateKey=%q passphrase=%q keepaliveInterval=%s readyTimeout=%s hostKey=%q knownHostsFile=%q",
		o.Host, o.Port, o.Username, mask(o.Password), mask(o.PrivateKey), mask(o.Passphrase),
		o.KeepaliveInterval, o.ReadyTimeout, o.HostKey, o.KnownHostsFile)
}

// GoString formats the options for %#v with secrets redacted.
func (o Options) GoString() string { return "sshexec.Options{" + o.String() + "}" }

// LogValue implements [slog.LogValuer] with secrets redacted.
func (o Options) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("host", o.Host),
		slog.Int("port", o.Port),
		slog.String("username", o.Username),
		slog.String("password", mask(o.Password)),
		slog.String("privateKey", mask(o.PrivateKey)),
		slog.String("passphrase", mask(o.Passphrase)),
		slog.Duration("keepaliveInterval", o.KeepaliveInterval),
		slog.Duration("readyTimeout", o.ReadyTimeout),
		slog.String("hostKey", o.HostKey),
		slog.String("knownHostsFile", o.KnownHostsFile),
	)
}
