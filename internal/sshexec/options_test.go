package sshexec

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/Supporterino/tarn/internal/config"
)

func noEnv(string) string { return "" }

func loadYAML(t *testing.T, yaml string) *config.Config {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(yaml), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(path, noEnv)
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	return cfg
}

func TestDecodeOptionsUpstreamExampleConfig(t *testing.T) { // scenario: Upstream example config
	cfg, err := config.Load("../../reference/democratic-csi/examples/zfs-generic-iscsi.yaml", noEnv)
	if err != nil {
		t.Fatal(err)
	}
	got, err := DecodeOptions(cfg)
	if err != nil {
		t.Fatalf("DecodeOptions: %v", err)
	}
	if got.Host != "server address" || got.Port != 22 || got.Username != "root" || got.Password != "" {
		t.Errorf("DecodeOptions = %#v, want host %q port 22 username root empty password", got, "server address")
	}
	if !strings.HasPrefix(got.PrivateKey, "-----BEGIN RSA PRIVATE KEY-----") {
		t.Errorf("PrivateKey does not start with the PEM header")
	}
	if got.KeepaliveInterval != 10*time.Second || got.ReadyTimeout != 20*time.Second {
		t.Errorf("keepalive %v ready %v, want 10s and 20s", got.KeepaliveInterval, got.ReadyTimeout)
	}
}

func TestDecodeOptions(t *testing.T) {
	defaults := Options{Port: 22, KeepaliveInterval: 10 * time.Second, ReadyTimeout: 20 * time.Second}
	tests := []struct {
		name string
		yaml string
		want Options
	}{
		{"missing section gives defaults", "driver: x\n", defaults},
		{"null section gives defaults", "sshConnection:\n", defaults},
		{"explicit zero keep-alive", "sshConnection:\n  keepaliveInterval: 0\n",
			Options{Port: 22, KeepaliveInterval: 0, ReadyTimeout: 20 * time.Second}},
		{"null keep-alive disables", "sshConnection:\n  keepaliveInterval: null\n",
			Options{Port: 22, KeepaliveInterval: 0, ReadyTimeout: 20 * time.Second}},
		{"negative keep-alive disables", "sshConnection:\n  keepaliveInterval: -5\n",
			Options{Port: 22, KeepaliveInterval: 0, ReadyTimeout: 20 * time.Second}},
		{"float milliseconds", "sshConnection:\n  keepaliveInterval: 1500.5\n  readyTimeout: 2500.0\n",
			Options{Port: 22, KeepaliveInterval: 1500500 * time.Microsecond, ReadyTimeout: 2500 * time.Millisecond}},
		{"ready timeout zero and null", "sshConnection:\n  readyTimeout: 0\n",
			Options{Port: 22, KeepaliveInterval: 10 * time.Second}},
		{"null ready timeout and port", "sshConnection:\n  readyTimeout: null\n  port: null\n", defaults},
		{"negative ready timeout gives default", "sshConnection:\n  readyTimeout: -1\n", defaults},
		{"numeric password after JSON coercion", "sshConnection:\n  password: \"123456\"\n  port: \"2222\"\n",
			Options{Port: 2222, Password: "123456", KeepaliveInterval: 10 * time.Second, ReadyTimeout: 20 * time.Second}},
		{"float password and null username", "sshConnection:\n  password: 1.5\n  username: null\n",
			Options{Port: 22, Password: "1.5", KeepaliveInterval: 10 * time.Second, ReadyTimeout: 20 * time.Second}},
		{"all keys and unknown ignored", `sshConnection:
  host: h
  port: 2200
  username: u
  password: pw
  privateKey: k
  passphrase: pp
  keepaliveInterval: 5000
  readyTimeout: 1000
  hostKey: hk
  knownHostsFile: /kh
  extra: ignored
`, Options{Host: "h", Port: 2200, Username: "u", Password: "pw", PrivateKey: "k", Passphrase: "pp",
			KeepaliveInterval: 5 * time.Second, ReadyTimeout: time.Second, HostKey: "hk", KnownHostsFile: "/kh"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := DecodeOptions(loadYAML(t, tc.yaml))
			if err != nil {
				t.Fatalf("DecodeOptions: %v", err)
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("DecodeOptions mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestDecodeOptionsInvalid(t *testing.T) { // scenario: Invalid type
	tests := []struct {
		name, yaml, key string
	}{
		{"port text", "sshConnection:\n  port: twenty-two\n", "sshConnection.port"},
		{"port zero", "sshConnection:\n  port: 0\n", "sshConnection.port"},
		{"port too large", "sshConnection:\n  port: 70000\n", "sshConnection.port"},
		{"port fraction", "sshConnection:\n  port: 22.5\n", "sshConnection.port"},
		{"section not a mapping", "sshConnection: hunter2\n", "sshConnection"},
		{"password bool", "sshConnection:\n  password: true\n", "sshConnection.password"},
		{"host list", "sshConnection:\n  host: [a, b]\n", "sshConnection.host"},
		{"private key mapping", "sshConnection:\n  privateKey: {a: b}\n", "sshConnection.privateKey"},
		{"keepalive text", "sshConnection:\n  keepaliveInterval: soon\n", "sshConnection.keepaliveInterval"},
		{"ready timeout bool", "sshConnection:\n  readyTimeout: true\n", "sshConnection.readyTimeout"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := DecodeOptions(loadYAML(t, tc.yaml))
			var oe *OptionError
			if !errors.As(err, &oe) {
				t.Fatalf("DecodeOptions error = %v, want *OptionError", err)
			}
			if oe.Key != tc.key || !strings.Contains(err.Error(), tc.key) {
				t.Errorf("DecodeOptions error = %q, want it to name %q", err, tc.key)
			}
			for _, leak := range []string{"twenty-two", "hunter2", "soon"} {
				if strings.Contains(err.Error(), leak) {
					t.Errorf("DecodeOptions error %q leaks the value %q", err, leak)
				}
			}
		})
	}
}

func TestOptionsFormattingRedacted(t *testing.T) { // scenario: Formatting options
	o := Options{Host: "h", Password: "pw-123", PrivateKey: "KEYDATA", Passphrase: "pp-456"}
	var jsonBuf, textBuf bytes.Buffer
	slog.New(slog.NewJSONHandler(&jsonBuf, nil)).Info("opts", "ssh", o)
	slog.New(slog.NewTextHandler(&textBuf, nil)).Info("opts", "ssh", &o)

	outputs := map[string]string{
		"%v":   fmt.Sprintf("%v", o),
		"%+v":  fmt.Sprintf("%+v", o),
		"%#v":  fmt.Sprintf("%#v", o),
		"%v *": fmt.Sprintf("%v", &o),
		"json": jsonBuf.String(),
		"text": textBuf.String(),
	}
	for name, out := range outputs {
		for _, secret := range []string{"pw-123", "KEYDATA", "pp-456"} {
			if strings.Contains(out, secret) {
				t.Errorf("%s output %q contains %q", name, out, secret)
			}
		}
		if !strings.Contains(out, "redacted") {
			t.Errorf("%s output %q does not contain redacted", name, out)
		}
	}
	if !json.Valid(bytes.TrimSpace(jsonBuf.Bytes())) {
		t.Errorf("slog JSON output %q is not valid JSON", jsonBuf.String())
	}
}

func TestOptionsFormattingEmptySecretsStayEmpty(t *testing.T) {
	if got := fmt.Sprintf("%v", Options{Host: "h"}); strings.Contains(got, "redacted") {
		t.Errorf("Options without secrets formats as %q, want no redacted", got)
	}
}
