package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	notImplemented = "tarn: server not implemented yet (see docs/roadmap.md)\n"
	startingPrefix = "starting csi server - go version: "
)

// writeConfig writes a driver config into a temp dir and returns the dir (symlinks resolved,
// because config.Path reports the real path and macOS temp dirs live behind /var) and the
// config file path as given to the command.
func writeConfig(t *testing.T) (resolvedDir, file string) {
	t.Helper()
	dir := t.TempDir()
	file = filepath.Join(dir, "c.yaml")
	if err := os.WriteFile(file, []byte("driver: nfs-client\n"), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatalf("EvalSymlinks(%q): %v", dir, err)
	}
	return resolved, file
}

func validArgs(file string, extra ...string) []string {
	return append([]string{
		"--driver-config-file=" + file, "--csi-version=1.5.0", "--csi-name=org.democratic-csi.nfs",
		"--csi-mode", "controller", "node", "--server-address=0.0.0.0", "--server-port=9000",
		"--server-socket=/csi/csi.sock",
	}, extra...)
}

// records decodes every JSON line of s.
func records(t *testing.T, s string) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(s), "\n") {
		if line == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("stdout line %q is not JSON: %v", line, err)
		}
		out = append(out, m)
	}
	return out
}

func startRecords(t *testing.T, stdout string) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, r := range records(t, stdout) {
		if msg, _ := r["message"].(string); strings.HasPrefix(msg, "starting csi server") {
			out = append(out, r)
		}
	}
	return out
}

func runCmd(argv0 string, args, environ []string) (code int, stdout, stderr string) {
	var o, e bytes.Buffer
	code = run(argv0, args, environ, &o, &e)
	return code, o.String(), e.String()
}

func TestRunStartupSequence(t *testing.T) {
	_, file := writeConfig(t)
	for _, name := range []string{"Valid run produces the start-up line", "Valid inputs end with not implemented"} {
		t.Run(name, func(t *testing.T) {
			code, stdout, stderr := runCmd("tarn", validArgs(file), nil)
			if code != 1 {
				t.Errorf("run(valid) exit code = %d, want 1", code)
			}
			if got := startRecords(t, stdout); len(got) != 1 {
				t.Errorf("run(valid) stdout has %d start-up records, want 1; stdout = %q", len(got), stdout)
			}
			if stderr != notImplemented {
				t.Errorf("run(valid) stderr = %q, want %q", stderr, notImplemented)
			}
		})
	}
}

func TestRunExitCodes(t *testing.T) {
	_, file := writeConfig(t)
	missing := filepath.Join(t.TempDir(), "nope.yaml")
	tests := []struct {
		name       string
		args       []string
		wantCode   int
		wantStdout bool
		stderrEq   string
		stderrHas  string
	}{
		{name: "Help and version exit 0 (help)", args: []string{"--help"}, wantStdout: true},
		{name: "Help and version exit 0 (version)", args: []string{"--version"}, wantStdout: true},
		{
			name: "Listener error exits 1",
			args: []string{
				"--driver-config-file=" + file, "--csi-version=1.5.0", "--csi-name=x",
			},
			wantCode: 1, stderrEq: "must listen on tcp and/or unix socket\n",
		},
		{name: "Missing required flag exits 1", args: nil, wantCode: 1, stderrHas: "is required"},
		{
			name:     "Unreadable config exits 1",
			args:     validArgs(missing),
			wantCode: 1, stderrHas: "failed parsing config file: " + missing,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			code, stdout, stderr := runCmd("tarn", tc.args, nil)
			if code != tc.wantCode {
				t.Errorf("run(%q) exit code = %d, want %d (stderr %q)", tc.args, code, tc.wantCode, stderr)
			}
			if tc.wantStdout && stdout == "" {
				t.Errorf("run(%q) stdout is empty, want output", tc.args)
			}
			if tc.stderrEq != "" && stderr != tc.stderrEq {
				t.Errorf("run(%q) stderr = %q, want %q", tc.args, stderr, tc.stderrEq)
			}
			if !strings.Contains(stderr, tc.stderrHas) {
				t.Errorf("run(%q) stderr = %q, want it to contain %q", tc.args, stderr, tc.stderrHas)
			}
		})
	}
}

func TestRunStartupMessage(t *testing.T) {
	t.Run("Start-up message text", testRunStartupMessage)
}

func testRunStartupMessage(t *testing.T) {
	dir, file := writeConfig(t)
	_, stdout, _ := runCmd("tarn", validArgs(file), nil)
	recs := startRecords(t, stdout)
	if len(recs) != 1 {
		t.Fatalf("run(valid) start-up records = %d, want 1; stdout = %q", len(recs), stdout)
	}
	r := recs[0]
	if r["level"] != "info" {
		t.Errorf("start-up level = %v, want info", r["level"])
	}
	msg, _ := r["message"].(string)
	if !strings.HasPrefix(msg, startingPrefix) {
		t.Errorf("start-up message = %q, want prefix %q", msg, startingPrefix)
	}
	want := "config file: " + filepath.Join(dir, "c.yaml") + ", csi-name: org.democratic-csi.nfs, csi-driver: nfs-client, " +
		"csi-mode: controller,node, csi-version: 1.5.0, address: 0.0.0.0:9000, socket: unix:///csi/csi.sock"
	if !strings.Contains(msg, want) {
		t.Errorf("start-up message = %q, want it to contain %q", msg, want)
	}
}

func TestRunStartupTextFormat(t *testing.T) {
	t.Run("Text logs on request", testRunStartupTextFormat)
}

func testRunStartupTextFormat(t *testing.T) {
	_, file := writeConfig(t)
	_, stdout, _ := runCmd("tarn", validArgs(file), []string{"TARN_LOG_FORMAT=text"})
	for line := range strings.SplitSeq(stdout, "\n") {
		if strings.Contains(line, "starting csi server") {
			for _, want := range []string{"product=tarn", "level=info"} {
				if !strings.Contains(line, want) {
					t.Errorf("text start-up line = %q, want it to contain %q", line, want)
				}
			}
			return
		}
	}
	t.Errorf("run with TARN_LOG_FORMAT=text: no start-up line in %q", stdout)
}

func TestRunStartupAttributes(t *testing.T) {
	_, file := writeConfig(t)
	tests := []struct {
		name    string
		environ []string
		version string
	}{
		{name: "Start-up attributes", version: "1.5.0"},
		{name: "Effective version is logged", environ: []string{"CSI_VERSION=1.9.0"}, version: "1.9.0"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, stdout, _ := runCmd("tarn", validArgs(file), tc.environ)
			recs := startRecords(t, stdout)
			if len(recs) != 1 {
				t.Fatalf("start-up records = %d, want 1; stdout = %q", len(recs), stdout)
			}
			r := recs[0]
			want := map[string]string{
				"driver": "nfs-client", "csi_name": "org.democratic-csi.nfs", "csi_mode": "controller,node",
				"csi_version": tc.version, "address": "0.0.0.0:9000", "socket": "unix:///csi/csi.sock",
				"service": "democratic-csi", "product": "tarn",
			}
			for k, v := range want {
				if r[k] != v {
					t.Errorf("start-up attribute %s = %v, want %q", k, r[k], v)
				}
			}
			if msg, _ := r["message"].(string); !strings.Contains(msg, "csi-version: "+tc.version+",") {
				t.Errorf("start-up message = %q, want csi-version: %s", msg, tc.version)
			}
		})
	}
}

func TestRunIgnoredNodeEnv(t *testing.T) {
	_, file := writeConfig(t)
	environ := []string{"NODE_ENV=production", "MANUAL_GC_INTERVAL=5"}
	const msg = "ignoring Node.js-only environment variable"

	ignored := func(t *testing.T, stdout string) (names []string) {
		t.Helper()
		for _, r := range records(t, stdout) {
			if r["message"] != msg {
				continue
			}
			if r["level"] != "debug" {
				t.Errorf("record level = %v, want debug", r["level"])
			}
			for k, v := range r {
				if v == "production" || v == "5" {
					t.Errorf("record attribute %s = %v leaks an environment value", k, v)
				}
			}
			n, _ := r["name"].(string)
			names = append(names, n)
		}
		return names
	}

	t.Run("Debug lines for Node variables", func(t *testing.T) {
		_, stdout, _ := runCmd("tarn", validArgs(file, "--log-level=debug"), environ)
		got := ignored(t, stdout)
		want := []string{"MANUAL_GC_INTERVAL", "NODE_ENV"}
		if !slices.Equal(got, want) {
			t.Errorf("ignored names = %q, want %q", got, want)
		}
	})
	t.Run("Hidden at info", func(t *testing.T) {
		_, stdout, _ := runCmd("tarn", validArgs(file), environ)
		if got := ignored(t, stdout); len(got) != 0 {
			t.Errorf("ignored names at info = %q, want none", got)
		}
	})
}

func TestRunCompatName(t *testing.T) {
	_, file := writeConfig(t)
	t.Run("Same start-up under the compatibility name", func(t *testing.T) {
		tarnCode, tarnOut, tarnErr := runCmd("tarn", validArgs(file), nil)
		code, out, stderr := runCmd("democratic-csi", validArgs(file), nil)
		if code != tarnCode {
			t.Errorf("exit code = %d, want %d", code, tarnCode)
		}
		if stderr != tarnErr {
			t.Errorf("stderr = %q, want %q", stderr, tarnErr)
		}
		a, b := startRecords(t, tarnOut), startRecords(t, out)
		if len(a) != 1 || len(b) != 1 || a[0]["message"] != b[0]["message"] {
			t.Errorf("start-up records = %v, want same message as %v", b, a)
		}
	})
	t.Run("Version under the compatibility name", func(t *testing.T) {
		code, stdout, _ := runCmd("democratic-csi", []string{"--version"}, nil)
		if code != 0 {
			t.Errorf("run(democratic-csi, --version) exit code = %d, want 0", code)
		}
		if !strings.HasSuffix(stdout, "(democratic-csi compatible)\n") {
			t.Errorf("run(democratic-csi, --version) stdout = %q, want suffix %q", stdout, "(democratic-csi compatible)\n")
		}
	})
}
