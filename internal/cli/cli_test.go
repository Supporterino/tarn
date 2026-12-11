package cli

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/Masterminds/semver/v3"
	"github.com/google/go-cmp/cmp"

	"github.com/Supporterino/tarn/internal/version"
)

func env(m map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) { v, ok := m[k]; return v, ok }
}

// mvc is the minimal valid command line.
func mvc(extra ...string) []string {
	return append([]string{
		"--driver-config-file=/c.yaml", "--csi-version=1.5.0",
		"--csi-name=org.democratic-csi.nfs", "--server-socket=/csi/csi.sock",
	}, extra...)
}

var semverCmp = cmp.Comparer(func(a, b *semver.Version) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.String() == b.String()
})

func wantMVC() *Options {
	return &Options{
		DriverConfigFile:            "/c.yaml",
		LogLevel:                    "info",
		LogFormat:                   "json",
		CSIVersion:                  "1.5.0",
		CSISemver:                   semver.MustParse("1.5.0"),
		CSIName:                     "org.democratic-csi.nfs",
		CSIModes:                    []string{"controller", "node"},
		ServerSocket:                "/csi/csi.sock",
		ServerSocketPermissionsMode: "0600",
	}
}

func parse(t *testing.T, argv0 string, args []string, e map[string]string) (*Options, string, error) {
	t.Helper()
	var out bytes.Buffer
	o, err := Parse(argv0, args, env(e), &out)
	return o, out.String(), err
}

func TestParseUpstreamFlagsAndDefaults(t *testing.T) {
	// The minimal valid command line also pins the flag defaults.
	for _, name := range []string{"Minimal valid command line", "Defaults applied"} {
		t.Run(name, func(t *testing.T) {
			o, _, err := parse(t, "tarn", mvc(), nil)
			if err != nil {
				t.Fatalf("Parse(mvc) error = %v", err)
			}
			if diff := cmp.Diff(wantMVC(), o, semverCmp); diff != "" {
				t.Errorf("Parse(mvc) mismatch (-want +got):\n%s", diff)
			}
		})
	}

	t.Run("Non-numeric port", func(t *testing.T) {
		_, _, err := parse(t, "tarn", mvc("--server-port=abc"), nil)
		if err == nil || !strings.Contains(err.Error(), "server-port") || !strings.Contains(err.Error(), "abc") {
			t.Errorf("Parse(--server-port=abc) error = %v, want it to name server-port and abc", err)
		}
	})
	t.Run("Non-numeric port from environment", func(t *testing.T) {
		_, _, err := parse(t, "tarn", mvc(), map[string]string{"TARN_SERVER_PORT": "abc"})
		if err == nil || !strings.Contains(err.Error(), "server-port") || !strings.Contains(err.Error(), "abc") {
			t.Errorf("Parse(TARN_SERVER_PORT=abc) error = %v, want it to name server-port and abc", err)
		}
	})
	t.Run("Missing driver-config-file with nil args", func(t *testing.T) {
		_, _, err := parse(t, "tarn", nil, nil)
		if err == nil || err.Error() != "driver-config-file is required" {
			t.Errorf("Parse(nil) error = %v, want driver-config-file is required", err)
		}
	})
}

func TestParseNonStrict(t *testing.T) {
	t.Run("Unknown flags and positional arguments are ignored", func(t *testing.T) {
		o, _, err := parse(t, "tarn", mvc("--some-future-flag=1", "extra"), nil)
		if err != nil {
			t.Fatalf("Parse error = %v", err)
		}
		if diff := cmp.Diff(wantMVC(), o, semverCmp); diff != "" {
			t.Errorf("Parse mismatch (-want +got):\n%s", diff)
		}
	})
}

func TestParseEnvPrecedence(t *testing.T) {
	noName := []string{"--driver-config-file=/c.yaml", "--csi-version=1.5.0", "--server-socket=/s"}
	tests := []struct {
		name string
		args []string
		env  map[string]string
		want string
	}{
		{"Flag wins over both environment variables", append([]string{"--csi-name=a"}, noName...), map[string]string{"TARN_CSI_NAME": "b", "DEMOCRATIC_CSI_CSI_NAME": "c"}, "a"},
		{"TARN alias wins over DEMOCRATIC_CSI", noName, map[string]string{"TARN_CSI_NAME": "b", "DEMOCRATIC_CSI_CSI_NAME": "c"}, "b"},
		{"Upstream variable alone", noName, map[string]string{"DEMOCRATIC_CSI_CSI_NAME": "c"}, "c"},
		{"Empty variable counts as unset", noName, map[string]string{"TARN_CSI_NAME": "", "DEMOCRATIC_CSI_CSI_NAME": "c"}, "c"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			o, _, err := parse(t, "tarn", tc.args, tc.env)
			if err != nil {
				t.Fatalf("Parse error = %v", err)
			}
			if o.CSIName != tc.want {
				t.Errorf("CSIName = %q, want %q", o.CSIName, tc.want)
			}
		})
	}
}

func TestParseEnvBindsEveryFlag(t *testing.T) {
	vars := map[string]string{
		"DRIVER_CONFIG_FILE":             "/env.yaml",
		"LOG_LEVEL":                      "debug",
		"CSI_VERSION":                    "1.9.0",
		"CSI_NAME":                       "n",
		"CSI_MODE":                       "node",
		"SERVER_ADDRESS":                 "0.0.0.0",
		"SERVER_PORT":                    "9000",
		"SERVER_SOCKET":                  "/env.sock",
		"SERVER_SOCKET_PERMISSIONS_MODE": "0660",
	}
	want := &Options{
		DriverConfigFile: "/env.yaml", LogLevel: "debug", LogFormat: "json",
		CSIVersion: "1.9.0", CSISemver: semver.MustParse("1.9.0"), CSIName: "n",
		CSIModes: []string{"node"}, ServerAddress: "0.0.0.0", ServerPort: 9000,
		ServerSocket: "/env.sock", ServerSocketPermissionsMode: "0660",
	}
	for _, prefix := range []string{"DEMOCRATIC_CSI_", "TARN_"} {
		t.Run("Every flag binds to both prefixes/"+prefix, func(t *testing.T) {
			e := map[string]string{}
			for k, v := range vars {
				e[prefix+k] = v
			}
			o, _, err := parse(t, "tarn", nil, e)
			if err != nil {
				t.Fatalf("Parse error = %v", err)
			}
			if diff := cmp.Diff(want, o, semverCmp); diff != "" {
				t.Errorf("Parse mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestParseCSIModeForms(t *testing.T) {
	base := []string{"--driver-config-file=/c.yaml", "--csi-version=1.5.0", "--server-socket=/s"}
	tests := []struct {
		name     string
		args     []string
		env      map[string]string
		want     []string
		wantName string
	}{
		{"Single value with equals", append([]string{"--csi-mode=controller", "--csi-name=n"}, base...), nil, []string{"controller"}, "n"},
		{"Repeated flag", append([]string{"--csi-mode=controller", "--csi-mode=node", "--csi-name=n"}, base...), nil, []string{"controller", "node"}, "n"},
		{"Space-separated values", append([]string{"--csi-mode", "controller", "node", "--csi-name=x"}, base...), nil, []string{"controller", "node"}, "x"},
		{"Environment value", append([]string{"--csi-name=n"}, base...), map[string]string{"DEMOCRATIC_CSI_CSI_MODE": "node"}, []string{"node"}, "n"},
		{"env split on comma and space", append([]string{"--csi-name=n"}, base...), map[string]string{"TARN_CSI_MODE": "node, controller"}, []string{"node", "controller"}, "n"},
		{"flag replaces env", append([]string{"--csi-mode=node", "--csi-name=n"}, base...), map[string]string{"TARN_CSI_MODE": "controller"}, []string{"node"}, "n"},
		{"Duplicates dropped", append([]string{"--csi-mode=node", "--csi-mode=controller", "--csi-mode=node", "--csi-name=n"}, base...), nil, []string{"node", "controller"}, "n"},
		{"after double dash untouched", append([]string{"--csi-name=n"}, append(base, "--", "--csi-mode", "storage")...), nil, []string{"controller", "node"}, "n"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			o, _, err := parse(t, "tarn", tc.args, tc.env)
			if err != nil {
				t.Fatalf("Parse error = %v", err)
			}
			if diff := cmp.Diff(tc.want, o.CSIModes); diff != "" {
				t.Errorf("CSIModes mismatch (-want +got):\n%s", diff)
			}
			if o.CSIName != tc.wantName {
				t.Errorf("CSIName = %q, want %q", o.CSIName, tc.wantName)
			}
		})
	}

	t.Run("Invalid mode", func(t *testing.T) {
		_, _, err := parse(t, "tarn", mvc("--csi-mode=storage"), nil)
		if err == nil {
			t.Fatal("Parse(--csi-mode=storage) error = nil")
		}
		for _, s := range []string{"csi-mode", "storage", "controller, node"} {
			if !strings.Contains(err.Error(), s) {
				t.Errorf("error %q does not contain %q", err, s)
			}
		}
	})
}

func TestParseRequiredFlags(t *testing.T) {
	tests := []struct {
		name string
		args []string
		env  map[string]string
		want string
	}{
		{"Missing csi-name", []string{"--driver-config-file=/c", "--csi-version=1.5.0", "--server-socket=/s"}, nil, "csi-name is required"},
		{"Missing driver-config-file", []string{"--csi-version=1.5.0", "--csi-name=n", "--server-socket=/s"}, nil, "driver-config-file is required"},
		{"no csi-version", []string{"--driver-config-file=/c", "--csi-name=n", "--server-socket=/s"}, nil, "csi-version is required"},
		{"empty flag value", []string{"--driver-config-file=", "--csi-version=1.5.0", "--csi-name=n", "--server-socket=/s"}, nil, "driver-config-file is required"},
		{"CSI_VERSION does not satisfy the requirement", []string{"--driver-config-file=/c", "--csi-name=n", "--server-socket=/s"}, map[string]string{"CSI_VERSION": "1.5.0"}, "csi-version is required"},
		{"Missing driver-config-file is reported first", nil, nil, "driver-config-file is required"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := parse(t, "tarn", tc.args, tc.env)
			if err == nil || err.Error() != tc.want {
				t.Errorf("Parse error = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestParseLogLevelChoices(t *testing.T) {
	t.Run("Invalid log level", func(t *testing.T) {
		_, _, err := parse(t, "tarn", mvc("--log-level=trace"), nil)
		if err == nil {
			t.Fatal("Parse(--log-level=trace) error = nil")
		}
		for _, s := range []string{"log-level", "trace", "error, warn, info, verbose, debug, silly"} {
			if !strings.Contains(err.Error(), s) {
				t.Errorf("error %q does not contain %q", err, s)
			}
		}
	})
}

func TestParseListenerRule(t *testing.T) {
	const msg = "must listen on tcp and/or unix socket"
	req := []string{"--driver-config-file=/c.yaml", "--csi-version=1.5.0", "--csi-name=n"}
	tests := []struct {
		name    string
		extra   []string
		wantErr bool
	}{
		{"No listener", nil, true},
		{"Port zero is absent", []string{"--server-port=0"}, true},
		{"Address alone satisfies the rule", []string{"--server-address=127.0.0.1"}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := parse(t, "tarn", append(append([]string{}, req...), tc.extra...), nil)
			if tc.wantErr && (err == nil || err.Error() != msg) {
				t.Errorf("Parse error = %v, want %q", err, msg)
			}
			if !tc.wantErr && err != nil {
				t.Errorf("Parse error = %v, want nil", err)
			}
		})
	}
}

func TestBindAddressAndSocket(t *testing.T) {
	tests := []struct {
		name          string
		extra         []string
		wantAddr      string
		wantSocket    string
		withoutSocket bool
	}{
		{"Both listeners", []string{"--server-address=0.0.0.0", "--server-port=9000"}, "0.0.0.0:9000", "unix:///csi/csi.sock", false},
		{"Socket already a URI", []string{"--server-socket=UNIX:///csi/csi.sock"}, "", "UNIX:///csi/csi.sock", false},
		{"Address without port", []string{"--server-address=127.0.0.1"}, "", "", true},
		{"ipv6 not bracketed", []string{"--server-address=::1", "--server-port=9000"}, "::1:9000", "", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			args := []string{"--driver-config-file=/c", "--csi-version=1.5.0", "--csi-name=n"}
			if !tc.withoutSocket {
				args = append(args, "--server-socket=/csi/csi.sock")
			}
			o, _, err := parse(t, "tarn", append(args, tc.extra...), nil)
			if err != nil {
				t.Fatalf("Parse error = %v", err)
			}
			if got := o.BindAddress(); got != tc.wantAddr {
				t.Errorf("BindAddress() = %q, want %q", got, tc.wantAddr)
			}
			if got := o.BindSocket(); got != tc.wantSocket {
				t.Errorf("BindSocket() = %q, want %q", got, tc.wantSocket)
			}
		})
	}
}

func TestParseCSIVersion(t *testing.T) {
	t.Run("CSI_VERSION overrides the flag", func(t *testing.T) {
		o, _, err := parse(t, "tarn", mvc(), map[string]string{"CSI_VERSION": "1.9.0"})
		if err != nil {
			t.Fatalf("Parse error = %v", err)
		}
		if o.CSIVersion != "1.9.0" || o.CSISemver == nil || !o.CSISemver.Equal(semver.MustParse("1.9.0")) {
			t.Errorf("CSIVersion = %q, CSISemver = %v, want 1.9.0", o.CSIVersion, o.CSISemver)
		}
	})
	t.Run("empty CSI_VERSION ignored", func(t *testing.T) {
		o, _, err := parse(t, "tarn", mvc(), map[string]string{"CSI_VERSION": ""})
		if err != nil || o.CSIVersion != "1.5.0" {
			t.Errorf("Parse = %v, %v, want 1.5.0", o, err)
		}
	})
	const (
		accepted = "Extended version accepted"
		rejected = "Version not in the list"
	)
	tests := []struct {
		name    string
		version string
		ok      bool
	}{
		{accepted, "0.2.0", true}, {accepted, "0.3.0", true}, {accepted, "1.0.0", true}, {accepted, "1.11.0", true},
		{accepted, "1.12.0", true}, {accepted, "1.14.0", true}, {rejected, "1.15.0", false}, {rejected, "1.5", false},
		{rejected, "v1.5.0", false}, {rejected, "0.1.0", false},
	}
	for _, tc := range tests {
		t.Run(tc.name+" "+tc.version, func(t *testing.T) {
			args := []string{"--driver-config-file=/c", "--csi-version=" + tc.version, "--csi-name=n", "--server-socket=/s"}
			_, _, err := parse(t, "tarn", args, nil)
			if tc.ok && err != nil {
				t.Errorf("Parse(--csi-version=%s) error = %v", tc.version, err)
			}
			if !tc.ok && (err == nil || !strings.Contains(err.Error(), "csi-version") || !strings.Contains(err.Error(), tc.version)) {
				t.Errorf("Parse(--csi-version=%s) error = %v, want it to name csi-version and the value", tc.version, err)
			}
		})
	}
	t.Run("Version not in the list from CSI_VERSION", func(t *testing.T) {
		_, _, err := parse(t, "tarn", mvc(), map[string]string{"CSI_VERSION": "2.0.0"})
		if err == nil || !strings.Contains(err.Error(), "2.0.0") {
			t.Errorf("Parse error = %v, want it to name 2.0.0", err)
		}
	})
}

func TestParseSandboxPath(t *testing.T) {
	args := func(p string) []string {
		return []string{"--driver-config-file=" + p, "--csi-version=1.5.0", "--csi-name=n", "--server-socket=/s"}
	}
	tests := []struct {
		name string
		env  map[string]string
		path string
		want string
	}{
		{"Windows HostProcess path", map[string]string{"CONTAINER_SANDBOX_MOUNT_POINT": `C:\C\0eac\`}, `C:\config\driver-config-file.yaml`, `C:\C\0eac\\config\driver-config-file.yaml`},
		{"No sandbox", nil, `C:\config\c.yaml`, `C:\config\c.yaml`},
		{"no drive letter", map[string]string{"CONTAINER_SANDBOX_MOUNT_POINT": "/m"}, "/etc/c.yaml", "/m/etc/c.yaml"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			o, _, err := parse(t, "tarn", args(tc.path), tc.env)
			if err != nil {
				t.Fatalf("Parse error = %v", err)
			}
			if o.DriverConfigFile != tc.want {
				t.Errorf("DriverConfigFile = %q, want %q", o.DriverConfigFile, tc.want)
			}
		})
	}
}

func TestParseLogFormat(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		want    string
		wantErr bool
	}{
		{"Text format default is json", nil, "json", false},
		{"empty", map[string]string{"TARN_LOG_FORMAT": ""}, "json", false},
		{"Text format", map[string]string{"TARN_LOG_FORMAT": "text"}, "text", false},
		{"json", map[string]string{"TARN_LOG_FORMAT": "json"}, "json", false},
		{"Invalid format", map[string]string{"TARN_LOG_FORMAT": "xml"}, "", true},
		{"Upstream-style name is not read", map[string]string{"DEMOCRATIC_CSI_LOG_FORMAT": "text"}, "json", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			o, _, err := parse(t, "tarn", mvc(), tc.env)
			if tc.wantErr {
				if err == nil || !strings.Contains(err.Error(), "TARN_LOG_FORMAT") || !strings.Contains(err.Error(), "xml") {
					t.Errorf("Parse error = %v, want it to name TARN_LOG_FORMAT and xml", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Parse error = %v", err)
			}
			if o.LogFormat != tc.want {
				t.Errorf("LogFormat = %q, want %q", o.LogFormat, tc.want)
			}
		})
	}
}

func TestParseLockBackend(t *testing.T) {
	const wantErr = `invalid value "etcd" for TARN_LOCK_BACKEND (choices: auto, memory, kubernetes)`
	tests := []struct {
		name    string
		env     map[string]string
		want    string
		wantErr string
	}{
		{"Override read", map[string]string{"TARN_LOCK_BACKEND": "kubernetes"}, "kubernetes", ""},
		{"auto", map[string]string{"TARN_LOCK_BACKEND": "auto"}, "auto", ""},
		{"memory", map[string]string{"TARN_LOCK_BACKEND": "memory"}, "memory", ""},
		{"Unset", nil, "", ""},
		{"Unset empty value", map[string]string{"TARN_LOCK_BACKEND": ""}, "", ""},
		{"Upstream prefix not read", map[string]string{"DEMOCRATIC_CSI_LOCK_BACKEND": "kubernetes"}, "", ""},
		{"Invalid value", map[string]string{"TARN_LOCK_BACKEND": "etcd"}, "", wantErr},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			o, _, err := parse(t, "tarn", mvc(), tc.env)
			if tc.wantErr != "" {
				if err == nil || err.Error() != tc.wantErr {
					t.Errorf("Parse error = %v, want %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Parse error = %v", err)
			}
			if o.LockBackend != tc.want {
				t.Errorf("LockBackend = %q, want %q", o.LockBackend, tc.want)
			}
		})
	}
}

func TestParseHelpAndVersion(t *testing.T) {
	info := version.Get().String()
	tests := []struct {
		name   string
		argv0  string
		args   []string
		suffix string
	}{
		{"Version as tarn", "tarn", []string{"--version"}, ""},
		{"version short", "tarn", []string{"-v"}, ""},
		{"Version under the compatibility name", "democratic-csi", []string{"--version"}, " (democratic-csi compatible)"},
		{"compat name exe", "democratic-csi.exe", []string{"-v"}, " (democratic-csi compatible)"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			o, out, err := parse(t, tc.argv0, tc.args, nil)
			if !errors.Is(err, ErrHandled) || o != nil {
				t.Fatalf("Parse(%v) = %v, %v, want ErrHandled", tc.args, o, err)
			}
			if want := "tarn " + info + tc.suffix + "\n"; out != want {
				t.Errorf("stdout = %q, want %q", out, want)
			}
		})
	}

	for _, flag := range []string{"--help", "-h"} {
		t.Run("Help "+flag, func(t *testing.T) {
			_, out, err := parse(t, "tarn", []string{flag}, nil)
			if !errors.Is(err, ErrHandled) {
				t.Fatalf("Parse(%s) error = %v, want ErrHandled", flag, err)
			}
			for _, s := range []string{
				"driver-config-file", "log-level", "csi-version", "csi-name", "csi-mode", "server-address",
				"server-port", "server-socket", "server-socket-permissions-mode", "version", "help",
			} {
				if !strings.Contains(out, s) {
					t.Errorf("help output does not mention %q:\n%s", s, out)
				}
			}
		})
	}
}

func TestParseCompatNameOptions(t *testing.T) {
	t.Run("Compatibility name parses like tarn", testParseCompatNameOptions)
}

func testParseCompatNameOptions(t *testing.T) {
	want, _, err := parse(t, "tarn", mvc(), nil)
	if err != nil {
		t.Fatalf("Parse(tarn) error = %v", err)
	}
	got, _, err := parse(t, "democratic-csi", mvc(), nil)
	if err != nil {
		t.Fatalf("Parse(democratic-csi) error = %v", err)
	}
	if diff := cmp.Diff(want, got, semverCmp); diff != "" {
		t.Errorf("Options differ by argv0 (-tarn +democratic-csi):\n%s", diff)
	}
}

func TestIgnoredNodeEnv(t *testing.T) {
	tests := []struct {
		name    string
		environ []string
		want    []string
	}{
		{"Node-only variables detected", []string{"NODE_ENV=production", "MANUAL_GC_INTERVAL=5", "PATH=/bin", "NODE_OPTIONS_CSI_1=--max-old-space-size=512", "GRPC_IMPLEMENTATION=grpc-js"},
			[]string{"GRPC_IMPLEMENTATION", "MANUAL_GC_INTERVAL", "NODE_ENV", "NODE_OPTIONS_CSI_1"}},
		{"None set", []string{"PATH=/bin", "HOME=/root"}, nil},
		{"duplicates and exact names", []string{"LOG_GRPC_SESSIONS=1", "LOG_GRPC_SESSIONS=2", "LOG_MEMORY_USAGE_X=a=b", "NODE_ENVX=1"},
			[]string{"LOG_GRPC_SESSIONS", "LOG_MEMORY_USAGE_X"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := IgnoredNodeEnv(tc.environ)
			if len(tc.want) == 0 {
				if len(got) != 0 {
					t.Errorf("IgnoredNodeEnv(%q) = %q, want none", tc.environ, got)
				}
				return
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("IgnoredNodeEnv(%q) mismatch (-want +got):\n%s", tc.environ, diff)
			}
		})
	}
}
