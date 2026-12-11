package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"

	"github.com/Supporterino/tarn/internal/config"
	"github.com/Supporterino/tarn/internal/driver"
	"github.com/Supporterino/tarn/internal/driver/base"
)

const startingPrefix = "starting csi server - go version: "

// writeConfig writes a driver config into a temp dir and returns the dir (symlinks resolved,
// because config.Path reports the real path and macOS temp dirs live behind /var) and the
// config file path as given to the command.
func writeConfig(t *testing.T) (resolvedDir, file string) {
	t.Helper()
	return writeDriverConfig(t, "nfs-client")
}

// writeDriverConfig is [writeConfig] for the named driver.
func writeDriverConfig(t *testing.T, driverName string) (resolvedDir, file string) {
	t.Helper()
	dir := t.TempDir()
	file = filepath.Join(dir, "c.yaml")
	if err := os.WriteFile(file, []byte("driver: "+driverName+"\n"), 0o600); err != nil {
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

// identityOnly is a driver with an Identity service and no Controller or Node service.
type identityOnly struct{ id csi.IdentityServer }

func (d identityOnly) Identity() csi.IdentityServer   { return d.id }
func (identityOnly) Controller() csi.ControllerServer { return nil }
func (identityOnly) Node() csi.NodeServer             { return nil }

// newIdentityDriver is the injected newDriverFunc of the serving tests.
func newIdentityDriver(_ context.Context, deps driver.Deps, cfg *config.Config) (driver.Driver, error) {
	id, err := base.NewIdentity(cfg, base.IdentityOptions{Name: deps.Options.CSIName, Version: "test"})
	if err != nil {
		return nil, err
	}
	return identityOnly{id: id}, nil
}

// fixture holds the files and the port of one serving run. The socket lives in a short temp
// dir because macOS limits unix socket paths to 104 bytes.
type fixture struct {
	dir, file, sock string
	port            int
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	dir, file := writeConfig(t)
	sockDir, err := os.MkdirTemp("", "tarn-")
	if err != nil {
		t.Fatalf("MkdirTemp: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(sockDir) })

	l, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen for a free port: %v", err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	if err := l.Close(); err != nil {
		t.Fatalf("close port probe: %v", err)
	}
	return fixture{dir: dir, file: file, sock: filepath.Join(sockDir, "csi.sock"), port: port}
}

// args returns the command line for modes (nil: controller and node).
func (f fixture) args(modes []string) []string {
	if modes == nil {
		modes = []string{"controller", "node"}
	}
	a := []string{
		"--driver-config-file=" + f.file, "--csi-version=1.5.0", "--csi-name=org.democratic-csi.nfs",
		"--csi-mode",
	}
	a = append(a, modes...)
	return append(a, "--server-address=127.0.0.1", "--server-port="+strconv.Itoa(f.port), "--server-socket="+f.sock)
}

type result struct {
	code           int
	stdout, stderr string
}

// serve runs runWith with the identity-only driver, waits for the socket, calls during (may be
// nil) and then delivers sig on the injected channel. It never sends a real process signal.
func serve(t *testing.T, argv0 string, args, environ []string, sock string, sig syscall.Signal, during func(t *testing.T)) result {
	t.Helper()
	return serveWith(t, newIdentityDriver, argv0, args, environ, sock, sig, during)
}

// serveWith is [serve] with the driver constructor injected.
func serveWith(t *testing.T, newDriver newDriverFunc, argv0 string, args, environ []string, sock string, sig syscall.Signal, during func(t *testing.T)) result {
	t.Helper()
	signals := make(chan os.Signal, 1)
	done := make(chan result, 1)
	go func() {
		var o, e bytes.Buffer
		code := runWith(argv0, args, environ, &o, &e, newDriver, signals)
		done <- result{code, o.String(), e.String()}
	}()

	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, err := os.Stat(sock); err == nil {
			break
		}
		select {
		case r := <-done:
			t.Fatalf("runWith(%q) returned before the socket appeared: %+v", args, r)
		default:
		}
		if time.Now().After(deadline) {
			signals <- sig
			<-done
			t.Fatalf("runWith(%q): socket %s did not appear", args, sock)
		}
		time.Sleep(5 * time.Millisecond)
	}
	if during != nil {
		during(t)
	}
	signals <- sig
	select {
	case r := <-done:
		return r
	case <-time.After(10 * time.Second):
		t.Fatalf("runWith(%q) did not return after %v", args, sig)
		return result{}
	}
}

// messageIndexes returns the positions of the records whose message starts with prefix.
func messageIndexes(recs []map[string]any, prefix string) []int {
	var out []int
	for i, r := range recs {
		if msg, _ := r["message"].(string); strings.HasPrefix(msg, prefix) {
			out = append(out, i)
		}
	}
	return out
}

func TestRunStartupSequence(t *testing.T) {
	t.Run("Valid run produces the start-up line (scenario: No cluster needed)", func(t *testing.T) {
		f := newFixture(t)
		r := serve(t, "tarn", f.args(nil), nil, f.sock, syscall.SIGTERM, nil)
		recs := records(t, r.stdout)
		init := messageIndexes(recs, "initializing csi driver: nfs-client")
		start := messageIndexes(recs, "starting csi server")
		end := messageIndexes(recs, "server fully shutdown, exiting")
		if len(init) != 1 || len(start) != 1 || len(end) != 1 {
			t.Fatalf("runWith(valid) records init=%v start=%v end=%v, want one each; stdout = %q", init, start, end, r.stdout)
		}
		if init[0] >= start[0] || start[0] >= end[0] {
			t.Errorf("runWith(valid) record order init=%d start=%d end=%d, want increasing", init[0], start[0], end[0])
		}
		if r.stderr != "" {
			t.Errorf("runWith(valid) stderr = %q, want empty", r.stderr)
		}
	})
	t.Run("Injected signal stops the run", func(t *testing.T) {
		f := newFixture(t)
		r := serve(t, "tarn", f.args(nil), nil, f.sock, syscall.SIGTERM, nil)
		if r.code != 15 {
			t.Errorf("runWith(SIGTERM) exit code = %d, want 15", r.code)
		}
	})
	t.Run("Exit code from the signal", func(t *testing.T) {
		f := newFixture(t)
		r := serve(t, "tarn", f.args(nil), nil, f.sock, syscall.SIGINT, nil)
		if r.code != 2 {
			t.Errorf("runWith(SIGINT) exit code = %d, want 2", r.code)
		}
		if _, err := os.Stat(f.sock); !os.IsNotExist(err) {
			t.Errorf("socket %s after shutdown: Stat error = %v, want not exist", f.sock, err)
		}
	})
}

func TestRunDriverErrors(t *testing.T) {
	tests := []struct {
		name, driver, stderr string
	}{
		{"Unported driver", "nfs-client", "driver nfs-client is not implemented in this build\n"},
		{"Unknown driver", "nfs", "invalid csi driver: nfs\n"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, file := writeDriverConfig(t, tc.driver)
			code, stdout, stderr := runCmd("tarn", validArgs(file), nil)
			if code != 1 {
				t.Errorf("run(driver %s) exit code = %d, want 1", tc.driver, code)
			}
			if stderr != tc.stderr {
				t.Errorf("run(driver %s) stderr = %q, want %q", tc.driver, stderr, tc.stderr)
			}
			if got := startRecords(t, stdout); len(got) != 0 {
				t.Errorf("run(driver %s) logged %d start-up records, want 0", tc.driver, len(got))
			}
		})
	}
}

func TestRunNodeOnlyMode(t *testing.T) {
	t.Run("Node-only mode", func(t *testing.T) {
		f := newFixture(t)
		serve(t, "tarn", f.args([]string{"node"}), nil, f.sock, syscall.SIGTERM, func(t *testing.T) {
			conn, err := grpc.NewClient("unix://"+f.sock, grpc.WithTransportCredentials(insecure.NewCredentials()))
			if err != nil {
				t.Fatalf("NewClient: %v", err)
			}
			defer func() { _ = conn.Close() }()
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()

			_, err = csi.NewNodeClient(conn).NodeGetCapabilities(ctx, &csi.NodeGetCapabilitiesRequest{}, grpc.WaitForReady(true))
			if status.Code(err) != codes.Unimplemented || status.Convert(err).Message() != "method NodeGetCapabilities not implemented" {
				t.Errorf("NodeGetCapabilities error = %v, want Unimplemented from the Node adapter", err)
			}
			_, err = csi.NewControllerClient(conn).ControllerGetCapabilities(ctx, &csi.ControllerGetCapabilitiesRequest{}, grpc.WaitForReady(true))
			if status.Code(err) != codes.Unimplemented || !strings.Contains(status.Convert(err).Message(), "unknown service") {
				t.Errorf("ControllerGetCapabilities error = %v, want Unimplemented unknown service", err)
			}
		})
	})
}

func TestRunBindFailure(t *testing.T) {
	t.Run("Bind failure", func(t *testing.T) {
		f := newFixture(t)
		// A regular file is never replaced, so binding the socket path fails.
		if err := os.WriteFile(f.sock, nil, 0o600); err != nil {
			t.Fatalf("write file at socket path: %v", err)
		}
		var o, e bytes.Buffer
		code := runWith("tarn", f.args(nil), nil, &o, &e, newIdentityDriver, make(chan os.Signal))
		if code != 1 {
			t.Errorf("runWith(bind failure) exit code = %d, want 1", code)
		}
		out := e.String()
		if strings.Count(out, "\n") != 1 || !strings.Contains(out, "listen unix "+f.sock) {
			t.Errorf("runWith(bind failure) stderr = %q, want one line naming the bind error", out)
		}
	})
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
	f := newFixture(t)
	r := serve(t, "tarn", f.args(nil), nil, f.sock, syscall.SIGTERM, nil)
	recs := startRecords(t, r.stdout)
	if len(recs) != 1 {
		t.Fatalf("runWith(valid) start-up records = %d, want 1; stdout = %q", len(recs), r.stdout)
	}
	rec := recs[0]
	if rec["level"] != "info" {
		t.Errorf("start-up level = %v, want info", rec["level"])
	}
	msg, _ := rec["message"].(string)
	if !strings.HasPrefix(msg, startingPrefix) {
		t.Errorf("start-up message = %q, want prefix %q", msg, startingPrefix)
	}
	want := "config file: " + filepath.Join(f.dir, "c.yaml") + ", csi-name: org.democratic-csi.nfs, csi-driver: nfs-client, " +
		"csi-mode: controller,node, csi-version: 1.5.0, address: 127.0.0.1:" + strconv.Itoa(f.port) + ", socket: unix://" + f.sock + ", lock-backend: memory"
	if !strings.Contains(msg, want) {
		t.Errorf("start-up message = %q, want it to contain %q", msg, want)
	}
}

func TestRunStartupTextFormat(t *testing.T) {
	t.Run("Text logs on request", testRunStartupTextFormat)
}

func testRunStartupTextFormat(t *testing.T) {
	f := newFixture(t)
	r := serve(t, "tarn", f.args(nil), []string{"TARN_LOG_FORMAT=text"}, f.sock, syscall.SIGTERM, nil)
	for line := range strings.SplitSeq(r.stdout, "\n") {
		if strings.Contains(line, "starting csi server") {
			for _, want := range []string{"product=tarn", "level=info"} {
				if !strings.Contains(line, want) {
					t.Errorf("text start-up line = %q, want it to contain %q", line, want)
				}
			}
			return
		}
	}
	t.Errorf("run with TARN_LOG_FORMAT=text: no start-up line in %q", r.stdout)
}

func TestRunStartupAttributes(t *testing.T) {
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
			f := newFixture(t)
			r := serve(t, "tarn", f.args(nil), tc.environ, f.sock, syscall.SIGTERM, nil)
			recs := startRecords(t, r.stdout)
			if len(recs) != 1 {
				t.Fatalf("start-up records = %d, want 1; stdout = %q", len(recs), r.stdout)
			}
			rec := recs[0]
			want := map[string]string{
				"driver": "nfs-client", "csi_name": "org.democratic-csi.nfs", "csi_mode": "controller,node",
				"csi_version": tc.version, "address": "127.0.0.1:" + strconv.Itoa(f.port), "socket": "unix://" + f.sock,
				"lock_backend": "memory", "service": "democratic-csi", "product": "tarn",
			}
			for k, v := range want {
				if rec[k] != v {
					t.Errorf("start-up attribute %s = %v, want %q", k, rec[k], v)
				}
			}
			if msg, _ := rec["message"].(string); !strings.Contains(msg, "csi-version: "+tc.version+",") {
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
	t.Run("Same start-up under the compatibility name", func(t *testing.T) {
		f := newFixture(t)
		tarn := serve(t, "tarn", f.args(nil), nil, f.sock, syscall.SIGTERM, nil)
		compat := serve(t, "democratic-csi", f.args(nil), nil, f.sock, syscall.SIGTERM, nil)
		if compat.code != tarn.code {
			t.Errorf("exit code = %d, want %d", compat.code, tarn.code)
		}
		if compat.stderr != tarn.stderr {
			t.Errorf("stderr = %q, want %q", compat.stderr, tarn.stderr)
		}
		a, b := startRecords(t, tarn.stdout), startRecords(t, compat.stdout)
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
