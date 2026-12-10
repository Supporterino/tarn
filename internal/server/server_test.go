package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/wrapperspb"

	"github.com/Supporterino/tarn/internal/logging"
	"github.com/Supporterino/tarn/internal/oplock"
)

const label = "ControllerNfsClientDriver"

// syncBuf is a bytes.Buffer that is safe to write from server goroutines while a test reads.
type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

// records decodes every JSON log line written so far.
func (s *syncBuf) records(t *testing.T) []map[string]any {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []map[string]any
	for line := range strings.SplitSeq(strings.TrimSpace(s.b.String()), "\n") {
		if line == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("log line %q is not JSON: %v", line, err)
		}
		out = append(out, m)
	}
	return out
}

func (s *syncBuf) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// messages returns the "message" of every record.
func (s *syncBuf) messages(t *testing.T) []string {
	t.Helper()
	var out []string
	for _, r := range s.records(t) {
		out = append(out, fmt.Sprint(r["message"]))
	}
	return out
}

// find returns the first record whose message starts with prefix.
func (s *syncBuf) find(t *testing.T, prefix string) (map[string]any, bool) {
	t.Helper()
	for _, r := range s.records(t) {
		if strings.HasPrefix(fmt.Sprint(r["message"]), prefix) {
			return r, true
		}
	}
	return nil, false
}

type testIdentity struct {
	csi.UnimplementedIdentityServer
	probe func(context.Context, *csi.ProbeRequest) (*csi.ProbeResponse, error)
}

func (i *testIdentity) Probe(ctx context.Context, req *csi.ProbeRequest) (*csi.ProbeResponse, error) {
	if i.probe != nil {
		return i.probe(ctx, req)
	}
	return &csi.ProbeResponse{Ready: wrapperspb.Bool(true)}, nil
}

type testController struct {
	csi.UnimplementedControllerServer
	createVolume   func(context.Context, *csi.CreateVolumeRequest) (*csi.CreateVolumeResponse, error)
	deleteVolume   func(context.Context, *csi.DeleteVolumeRequest) (*csi.DeleteVolumeResponse, error)
	createSnapshot func(context.Context, *csi.CreateSnapshotRequest) (*csi.CreateSnapshotResponse, error)
}

func (c *testController) CreateVolume(ctx context.Context, r *csi.CreateVolumeRequest) (*csi.CreateVolumeResponse, error) {
	return c.createVolume(ctx, r)
}

func (c *testController) DeleteVolume(ctx context.Context, r *csi.DeleteVolumeRequest) (*csi.DeleteVolumeResponse, error) {
	return c.deleteVolume(ctx, r)
}

func (c *testController) CreateSnapshot(ctx context.Context, r *csi.CreateSnapshotRequest) (*csi.CreateSnapshotResponse, error) {
	return c.createSnapshot(ctx, r)
}

type testNode struct {
	csi.UnimplementedNodeServer
	stage func(context.Context, *csi.NodeStageVolumeRequest) (*csi.NodeStageVolumeResponse, error)
}

func (n *testNode) NodeStageVolume(ctx context.Context, r *csi.NodeStageVolumeRequest) (*csi.NodeStageVolumeResponse, error) {
	return n.stage(ctx, r)
}

type testDriver struct {
	id   csi.IdentityServer
	ctrl csi.ControllerServer
	node csi.NodeServer
}

func (d testDriver) Identity() csi.IdentityServer     { return d.id }
func (d testDriver) Controller() csi.ControllerServer { return d.ctrl }
func (d testDriver) Node() csi.NodeServer             { return d.node }

type result struct {
	code int
	err  error
}

// running is a Run in a goroutine.
type running struct {
	sock    string
	logs    *syncBuf
	locker  oplock.Locker
	sigs    chan os.Signal
	cancel  context.CancelFunc
	done    chan result
	once    sync.Once
	waited  sync.Once
	outcome result
}

// shortDir returns a temp dir with a path short enough for a unix socket on macOS.
func shortDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "tarn-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

// start runs Run with cfg. Missing Driver, Logger, Locker, DriverLabel and listeners get test
// defaults (an Identity-only driver and a fresh unix socket). It returns once the listener
// accepts connections.
func start(t *testing.T, cfg Config) *running {
	t.Helper()
	r := &running{logs: &syncBuf{}, sigs: make(chan os.Signal, 1), done: make(chan result, 1)}
	if cfg.Driver == nil {
		cfg.Driver = testDriver{id: &testIdentity{}}
	}
	if cfg.Logger == nil {
		cfg.Logger = logging.New(slog.LevelDebug, logging.FormatJSON, r.logs)
	}
	if cfg.Locker == nil {
		l, err := oplock.New(oplock.BackendMemory)
		if err != nil {
			t.Fatal(err)
		}
		cfg.Locker = l
	}
	r.locker = cfg.Locker
	if cfg.DriverLabel == "" {
		cfg.DriverLabel = label
	}
	if cfg.Socket == "" && cfg.TCPAddress == "" {
		cfg.Socket = filepath.Join(shortDir(t), "csi.sock")
	}
	r.sock = cfg.Socket
	if len(r.sock) >= len("unix://") && strings.EqualFold(r.sock[:len("unix://")], "unix://") {
		r.sock = r.sock[len("unix://"):]
	}

	ctx, cancel := context.WithCancel(context.Background())
	r.cancel = cancel
	go func() {
		code, err := Run(ctx, cfg, r.sigs)
		r.done <- result{code, err}
	}()
	t.Cleanup(func() { r.stop(t) })

	if cfg.Socket != "" {
		waitListening(t, "unix", r.sock, r.done)
	}
	if cfg.TCPAddress != "" && !strings.HasSuffix(cfg.TCPAddress, ":0") { // port 0: the bound port is unknown
		waitListening(t, "tcp", cfg.TCPAddress, r.done)
	}
	return r
}

// stop cancels the context and waits for Run to return; it is safe to call repeatedly.
func (r *running) stop(t *testing.T) result {
	t.Helper()
	r.once.Do(r.cancel)
	return r.wait(t)
}

// wait returns Run's result; the first call receives it and later calls return the same value.
func (r *running) wait(t *testing.T) result {
	t.Helper()
	r.waited.Do(func() {
		select {
		case r.outcome = <-r.done:
		case <-time.After(10 * time.Second):
			t.Error("Run did not return")
		}
	})
	return r.outcome
}

func waitListening(t *testing.T, network, addr string, done chan result) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case res := <-done:
			t.Fatalf("Run returned early: %d, %v", res.code, res.err)
		default:
		}
		if c, err := (&net.Dialer{}).DialContext(context.Background(), network, addr); err == nil {
			_ = c.Close()
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("nothing listening on %s %s", network, addr)
}

func dial(t *testing.T, target string) *grpc.ClientConn {
	t.Helper()
	conn, err := grpc.NewClient(target, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func (r *running) conn(t *testing.T) *grpc.ClientConn { return dial(t, "unix://"+r.sock) }

func callCtx(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	return ctx
}

func listen(network, addr string) (net.Listener, error) {
	return (&net.ListenConfig{}).Listen(context.Background(), network, addr)
}

func freePort(t *testing.T) string {
	t.Helper()
	l, err := listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	return addr
}

func wantCode(t *testing.T, what string, err error, code codes.Code, msg string) {
	t.Helper()
	if got := status.Code(err); got != code {
		t.Errorf("%s: code = %v (%v), want %v", what, got, err, code)
		return
	}
	if got := status.Convert(err).Message(); !strings.Contains(got, msg) {
		t.Errorf("%s: message = %q, want it to contain %q", what, got, msg)
	}
}

// --- grpc-server scenarios ---

func TestRunNoListener(t *testing.T) {
	code, err := Run(context.Background(), Config{Driver: testDriver{id: &testIdentity{}}}, nil)
	if code != 1 || err == nil || !strings.Contains(err.Error(), "must listen on tcp and/or unix socket") {
		t.Errorf("Run(no listener) = %d, %v, want 1 and a must-listen error", code, err)
	}
}

func TestRunUnixPrefix(t *testing.T) {
	path := filepath.Join(shortDir(t), "csi.sock")
	for _, prefix := range []string{"unix://", "UNIX://"} {
		t.Run(prefix, func(t *testing.T) {
			r := start(t, Config{Socket: prefix + path})
			if _, err := os.Stat(path); err != nil {
				t.Fatalf("socket file: %v", err)
			}
			if _, err := csi.NewIdentityClient(r.conn(t)).Probe(callCtx(t), &csi.ProbeRequest{}); err != nil {
				t.Errorf("Probe over %s socket: %v", prefix, err)
			}
			r.stop(t)
		})
	}
}

func TestRunInvalidSocketMode(t *testing.T) {
	path := filepath.Join(shortDir(t), "csi.sock")
	code, err := Run(context.Background(), Config{Socket: path, SocketMode: "rw-r--r--", Driver: testDriver{id: &testIdentity{}}}, nil)
	if code != 1 || err == nil || !strings.Contains(err.Error(), "server-socket-permissions-mode") {
		t.Errorf("Run(invalid mode) = %d, %v, want 1 and a server-socket-permissions-mode error", code, err)
	}
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("socket file after invalid mode: Lstat error = %v, want not exist", err)
	}
}

func TestRunInvalidSocketModeOpensNoTCPListener(t *testing.T) {
	addr := freePort(t)
	code, _ := Run(context.Background(), Config{TCPAddress: addr, Socket: filepath.Join(shortDir(t), "s"), SocketMode: "9z", Driver: testDriver{id: &testIdentity{}}}, nil)
	if code != 1 {
		t.Fatalf("Run code = %d, want 1", code)
	}
	l, err := listen("tcp", addr)
	if err != nil {
		t.Fatalf("tcp port still bound after invalid mode: %v", err)
	}
	_ = l.Close()
}

func TestRunBothListeners(t *testing.T) {
	addr := freePort(t)
	r := start(t, Config{TCPAddress: addr, Socket: filepath.Join(shortDir(t), "csi.sock")})
	for _, target := range []string{"unix://" + r.sock, "passthrough:///" + addr} {
		if _, err := csi.NewIdentityClient(dial(t, target)).Probe(callCtx(t), &csi.ProbeRequest{}); err != nil {
			t.Errorf("Probe over %s: %v", target, err)
		}
	}
}

func TestRunTCPPortZero(t *testing.T) {
	r := start(t, Config{TCPAddress: "127.0.0.1:0"})
	r.sigs <- syscall.SIGTERM // a signal is only read after the listener is bound
	if res := r.wait(t); res.code != 15 || res.err != nil {
		t.Errorf("Run(tcp :0) = %d, %v, want 15, nil", res.code, res.err)
	}
}

func TestRunTCPBindFailureClosesNothingLeft(t *testing.T) {
	l, err := listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	path := filepath.Join(shortDir(t), "csi.sock")
	code, err := Run(context.Background(), Config{TCPAddress: l.Addr().String(), Socket: path, Driver: testDriver{id: &testIdentity{}}}, nil)
	if code != 1 || err == nil {
		t.Errorf("Run(tcp in use) = %d, %v, want 1 and an error", code, err)
	}
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("socket created despite tcp failure: %v", err)
	}
}

func TestRunStaleSocketReplaced(t *testing.T) {
	path := filepath.Join(shortDir(t), "csi.sock")
	l, err := listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	ul, ok := l.(*net.UnixListener)
	if !ok {
		t.Fatalf("listener is %T, want *net.UnixListener", l)
	}
	ul.SetUnlinkOnClose(false)
	if err := ul.Close(); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Lstat(path); err != nil || fi.Mode()&os.ModeSocket == 0 {
		t.Fatalf("stale socket not left behind: %v", err)
	}

	r := start(t, Config{Socket: path})
	if _, err := csi.NewIdentityClient(r.conn(t)).Probe(callCtx(t), &csi.ProbeRequest{}); err != nil {
		t.Errorf("Probe after stale socket replaced: %v", err)
	}
}

func TestRunRegularFileIsNotRemoved(t *testing.T) {
	path := filepath.Join(shortDir(t), "csi.sock")
	if err := os.WriteFile(path, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, err := Run(context.Background(), Config{Socket: path, Driver: testDriver{id: &testIdentity{}}}, nil)
	if code != 1 || err == nil {
		t.Errorf("Run(regular file) = %d, %v, want 1 and an error", code, err)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "keep" {
		t.Errorf("regular file after Run = %q, %v, want it untouched", b, err)
	}
}

func TestRunPermissionsApplied(t *testing.T) {
	r := start(t, Config{Socket: filepath.Join(shortDir(t), "csi.sock"), SocketMode: "0660"})
	fi, err := os.Stat(r.sock)
	if err != nil {
		t.Fatal(err)
	}
	if got := fi.Mode().Perm(); got != 0o660 {
		t.Skipf("filesystem ignored chmod: mode = %v", got)
	}
}

func TestRunDefaultSocketMode(t *testing.T) {
	r := start(t, Config{})
	fi, err := os.Stat(r.sock)
	if err != nil {
		t.Fatal(err)
	}
	if got := fi.Mode().Perm(); got != 0o600 {
		t.Skipf("filesystem ignored chmod: mode = %v", got)
	}
}

func TestRunNodeOnly(t *testing.T) {
	r := start(t, Config{Node: true, Driver: testDriver{id: &testIdentity{}, node: &testNode{}}})
	conn := r.conn(t)

	_, err := csi.NewControllerClient(conn).ControllerGetCapabilities(callCtx(t), &csi.ControllerGetCapabilitiesRequest{})
	wantCode(t, "ControllerGetCapabilities", err, codes.Unimplemented, "unknown service csi.v1.Controller")

	_, err = csi.NewNodeClient(conn).NodeGetCapabilities(callCtx(t), &csi.NodeGetCapabilitiesRequest{})
	wantCode(t, "NodeGetCapabilities", err, codes.Unimplemented, "method NodeGetCapabilities not implemented")
}

func TestRunSIGTERM(t *testing.T) {
	r := start(t, Config{})
	r.sigs <- syscall.SIGTERM
	res := r.wait(t)
	if res.code != 15 || res.err != nil {
		t.Errorf("Run after SIGTERM = %d, %v, want 15, nil", res.code, res.err)
	}
	if _, err := os.Lstat(r.sock); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("socket after shutdown: Lstat error = %v, want not exist", err)
	}
	want := []string{
		"running server shutdown, exit code: 15 (SIGTERM)",
		"grpc server gracefully closed all connections",
		"server fully shutdown, exiting",
	}
	got := r.logs.messages(t)
	next := 0
	for _, m := range got {
		if next < len(want) && m == want[next] {
			next++
		}
	}
	if next != len(want) {
		t.Errorf("shutdown log messages = %q, want %q in order", got, want)
	}
}

func TestRunInFlightRequestCompletes(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	ctrl := &testController{deleteVolume: func(context.Context, *csi.DeleteVolumeRequest) (*csi.DeleteVolumeResponse, error) {
		close(started)
		<-release
		return &csi.DeleteVolumeResponse{}, nil
	}}
	r := start(t, Config{Controller: true, Driver: testDriver{id: &testIdentity{}, ctrl: ctrl}})
	client := csi.NewControllerClient(r.conn(t))

	callErr := make(chan error, 1)
	go func() {
		_, err := client.DeleteVolume(callCtx(t), &csi.DeleteVolumeRequest{VolumeId: "v1"})
		callErr <- err
	}()
	<-started
	r.sigs <- syscall.SIGTERM

	select {
	case res := <-r.done:
		t.Fatalf("Run returned %d, %v while a request was in flight", res.code, res.err)
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	if err := <-callErr; err != nil {
		t.Errorf("in-flight DeleteVolume: %v, want success", err)
	}
	if res := r.wait(t); res.code != 15 || res.err != nil {
		t.Errorf("Run = %d, %v, want 15, nil", res.code, res.err)
	}
}

func TestRunContextCancelled(t *testing.T) {
	r := start(t, Config{})
	res := r.stop(t)
	if res.code != 0 || res.err != nil {
		t.Errorf("Run after cancel = %d, %v, want 0, nil", res.code, res.err)
	}
	if _, err := os.Lstat(r.sock); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("socket after cancel: Lstat error = %v, want not exist", err)
	}
	msgs := r.logs.messages(t)
	if len(msgs) == 0 || msgs[len(msgs)-1] != "server fully shutdown, exiting" {
		t.Errorf("log messages = %q, want last to be the fully-shutdown line", msgs)
	}
	for _, m := range msgs {
		if strings.Contains(m, "exit code") {
			t.Errorf("unexpected exit code line after cancel: %q", m)
		}
	}
}

type otherSignal struct{}

func (otherSignal) Signal()        {}
func (otherSignal) String() string { return "other" }

func TestExitCode(t *testing.T) {
	tests := []struct {
		sig  os.Signal
		code int
		name string
	}{
		{syscall.SIGINT, 2, "SIGINT"},
		{syscall.SIGTERM, 15, "SIGTERM"},
		{otherSignal{}, 1, "other"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			code, name := exitCode(tc.sig)
			if code != tc.code || name != tc.name {
				t.Errorf("exitCode(%v) = %d, %q, want %d, %q", tc.sig, code, name, tc.code, tc.name)
			}
		})
	}
}

func TestShutdownSignalsContainsInterruptAndTerminate(t *testing.T) {
	got := ShutdownSignals()
	for _, want := range []os.Signal{syscall.SIGINT, syscall.SIGTERM} {
		found := false
		for _, s := range got {
			found = found || s == want
		}
		if !found {
			t.Errorf("ShutdownSignals() = %v, missing %v", got, want)
		}
	}
}

// --- request-pipeline scenarios ---

func TestPipelineDeadlineReachesHandler(t *testing.T) {
	gotDeadline := make(chan bool, 1)
	id := &testIdentity{probe: func(ctx context.Context, _ *csi.ProbeRequest) (*csi.ProbeResponse, error) {
		_, ok := ctx.Deadline()
		gotDeadline <- ok
		return &csi.ProbeResponse{}, nil
	}}
	r := start(t, Config{Driver: testDriver{id: id}})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := csi.NewIdentityClient(r.conn(t)).Probe(ctx, &csi.ProbeRequest{}); err != nil {
		t.Fatal(err)
	}
	if !<-gotDeadline {
		t.Error("handler ctx has no deadline, want the client's")
	}
}

func TestPipelineRequestAndResponseLines(t *testing.T) {
	r := start(t, Config{})
	if _, err := csi.NewIdentityClient(r.conn(t)).Probe(callCtx(t), &csi.ProbeRequest{}); err != nil {
		t.Fatal(err)
	}
	msgs := r.logs.messages(t)
	const reqLine = "new request - driver: " + label + ` method: Probe call: {"request":{}}`
	const respPrefix = "new response - driver: " + label + " method: Probe response: "
	reqAt, respAt := -1, -1
	for i, m := range msgs {
		if m == reqLine {
			reqAt = i
		}
		if strings.HasPrefix(m, respPrefix) {
			respAt = i
			var resp map[string]any
			if err := json.Unmarshal([]byte(strings.TrimPrefix(m, respPrefix)), &resp); err != nil {
				t.Errorf("response JSON: %v", err)
			} else if _, ok := resp["ready"]; !ok {
				t.Errorf("response %v has no ready field", resp)
			}
		}
	}
	if reqAt < 0 || respAt < reqAt {
		t.Errorf("log = %q, want request line then response line", msgs)
	}
}

func TestPipelineSecretsAbsentFromLogs(t *testing.T) {
	node := &testNode{stage: func(context.Context, *csi.NodeStageVolumeRequest) (*csi.NodeStageVolumeResponse, error) {
		return &csi.NodeStageVolumeResponse{}, nil
	}}
	r := start(t, Config{Node: true, Driver: testDriver{id: &testIdentity{}, node: node}})
	_, err := csi.NewNodeClient(r.conn(t)).NodeStageVolume(callCtx(t), &csi.NodeStageVolumeRequest{
		VolumeId: "v1", StagingTargetPath: "/stage", Secrets: map[string]string{"password": "hunter2"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(r.logs.String(), "hunter2") {
		t.Errorf("logs contain the secret: %s", r.logs.String())
	}
	rec, ok := r.logs.find(t, "new request - driver: "+label+" method: NodeStageVolume")
	if !ok || !strings.Contains(fmt.Sprint(rec["message"]), `"secrets":"redacted"`) {
		t.Errorf("request line = %v, want it to contain \"secrets\":\"redacted\"", rec["message"])
	}
}

func TestPipelineErrors(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		code     codes.Code
		message  string
		logError string
	}{
		{"plain error", errors.New("boom"), codes.Internal, "boom", "boom"},
		{"wrapped plain error", fmt.Errorf("zfs list: %w", errors.New("exit 1")), codes.Internal, "zfs list: exit 1", "zfs list: exit 1"},
		{"status error passes", status.Error(codes.NotFound, "volume v1 not found"), codes.NotFound, "volume v1 not found", "volume v1 not found"},
		{"wrapped status error passes", fmt.Errorf("delete: %w", status.Error(codes.NotFound, "volume v1 not found")), codes.NotFound, "volume v1 not found", "volume v1 not found"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctrl := &testController{deleteVolume: func(context.Context, *csi.DeleteVolumeRequest) (*csi.DeleteVolumeResponse, error) {
				return nil, tc.err
			}}
			r := start(t, Config{Controller: true, Driver: testDriver{id: &testIdentity{}, ctrl: ctrl}})
			_, err := csi.NewControllerClient(r.conn(t)).DeleteVolume(callCtx(t), &csi.DeleteVolumeRequest{VolumeId: "v1"})
			if status.Code(err) != tc.code || status.Convert(err).Message() != tc.message {
				t.Errorf("DeleteVolume error = %v, want %v %q", err, tc.code, tc.message)
			}

			var errRecords int
			for _, rec := range r.logs.records(t) {
				m := fmt.Sprint(rec["message"])
				if strings.HasPrefix(m, "new response") {
					t.Errorf("unexpected response line after error: %q", m)
				}
				if rec["level"] == "error" {
					errRecords++
					want := "handler error - driver: " + label + " method: DeleteVolume error: " + tc.logError
					if m != want {
						t.Errorf("error record = %q, want %q", m, want)
					}
				}
			}
			if errRecords != 1 {
				t.Errorf("got %d error records, want 1", errRecords)
			}
		})
	}
}

func TestPipelinePanicBecomesInternal(t *testing.T) {
	var mu sync.Mutex
	calls := 0
	ctrl := &testController{deleteVolume: func(context.Context, *csi.DeleteVolumeRequest) (*csi.DeleteVolumeResponse, error) {
		mu.Lock()
		defer mu.Unlock()
		calls++
		if calls == 1 {
			panic("kaboom")
		}
		return &csi.DeleteVolumeResponse{}, nil
	}}
	r := start(t, Config{Controller: true, Driver: testDriver{id: &testIdentity{}, ctrl: ctrl}})
	client := csi.NewControllerClient(r.conn(t))

	_, err := client.DeleteVolume(callCtx(t), &csi.DeleteVolumeRequest{VolumeId: "v1"})
	wantCode(t, "panicking DeleteVolume", err, codes.Internal, "panic: kaboom")
	if _, err := client.DeleteVolume(callCtx(t), &csi.DeleteVolumeRequest{VolumeId: "v1"}); err != nil {
		t.Errorf("second DeleteVolume after panic: %v, want it to reach the handler (lock released)", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if calls != 2 {
		t.Errorf("handler calls = %d, want 2", calls)
	}

	var found bool
	for _, rec := range r.logs.records(t) {
		if rec["level"] != "error" {
			continue
		}
		found = true
		want := "handler error - driver: " + label + " method: DeleteVolume error: panic: kaboom"
		if rec["message"] != want {
			t.Errorf("error record = %q, want %q", rec["message"], want)
		}
		if s, _ := rec["stack"].(string); s == "" {
			t.Errorf("error record has no stack: %v", rec)
		}
	}
	if !found {
		t.Error("no error record for the panic")
	}
}

func TestPipelineShortMethodNameAndLockKey(t *testing.T) {
	ctrl := &testController{createVolume: func(context.Context, *csi.CreateVolumeRequest) (*csi.CreateVolumeResponse, error) {
		return &csi.CreateVolumeResponse{}, nil
	}}
	r := start(t, Config{Controller: true, Driver: testDriver{id: &testIdentity{}, ctrl: ctrl}})
	release, err := r.locker.TryLock(context.Background(), "create_volume_name_n1")
	if err != nil {
		t.Fatal(err)
	}
	defer release()

	_, err = csi.NewControllerClient(r.conn(t)).CreateVolume(callCtx(t), &csi.CreateVolumeRequest{Name: "n1"})
	wantCode(t, "CreateVolume", err, codes.Aborted, `["create_volume_name_n1"]`)
	if _, ok := r.logs.find(t, "new request - driver: "+label+" method: CreateVolume call:"); !ok {
		t.Errorf("no request line with method: CreateVolume in %q", r.logs.messages(t))
	}
	if _, ok := r.logs.find(t, `operation lock keys: ["create_volume_name_n1"]`); !ok {
		t.Errorf("no operation lock keys line in %q", r.logs.messages(t))
	}
}

func TestPipelineConcurrentCallOnSameKey(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	ctrl := &testController{deleteVolume: func(context.Context, *csi.DeleteVolumeRequest) (*csi.DeleteVolumeResponse, error) {
		close(started)
		<-release
		return &csi.DeleteVolumeResponse{}, nil
	}}
	r := start(t, Config{Controller: true, Driver: testDriver{id: &testIdentity{}, ctrl: ctrl}})
	client := csi.NewControllerClient(r.conn(t))

	first := make(chan error, 1)
	go func() {
		_, err := client.DeleteVolume(callCtx(t), &csi.DeleteVolumeRequest{VolumeId: "v1"})
		first <- err
	}()
	<-started
	_, err := client.DeleteVolume(callCtx(t), &csi.DeleteVolumeRequest{VolumeId: "v1"})
	wantCode(t, "second DeleteVolume", err, codes.Aborted, `operation locked due to in progress operation(s): ["volume_id_v1"]`)
	close(release)
	if err := <-first; err != nil {
		t.Errorf("first DeleteVolume: %v", err)
	}
}

func TestPipelineLockReleasedAfterError(t *testing.T) {
	var mu sync.Mutex
	calls := 0
	ctrl := &testController{deleteVolume: func(context.Context, *csi.DeleteVolumeRequest) (*csi.DeleteVolumeResponse, error) {
		mu.Lock()
		defer mu.Unlock()
		calls++
		return nil, errors.New("fail")
	}}
	r := start(t, Config{Controller: true, Driver: testDriver{id: &testIdentity{}, ctrl: ctrl}})
	client := csi.NewControllerClient(r.conn(t))
	for range 2 {
		_, err := client.DeleteVolume(callCtx(t), &csi.DeleteVolumeRequest{VolumeId: "v1"})
		wantCode(t, "DeleteVolume", err, codes.Internal, "fail")
	}
	mu.Lock()
	defer mu.Unlock()
	if calls != 2 {
		t.Errorf("handler calls = %d, want 2 (lock released after error)", calls)
	}
}

func TestPipelineAllRequestKeysInMessage(t *testing.T) {
	ctrl := &testController{createSnapshot: func(context.Context, *csi.CreateSnapshotRequest) (*csi.CreateSnapshotResponse, error) {
		return &csi.CreateSnapshotResponse{}, nil
	}}
	r := start(t, Config{Controller: true, Driver: testDriver{id: &testIdentity{}, ctrl: ctrl}})
	release, err := r.locker.TryLock(context.Background(), "volume_id_src1")
	if err != nil {
		t.Fatal(err)
	}
	_, err = csi.NewControllerClient(r.conn(t)).CreateSnapshot(callCtx(t), &csi.CreateSnapshotRequest{Name: "n1", SourceVolumeId: "src1"})
	wantCode(t, "CreateSnapshot", err, codes.Aborted,
		`operation locked due to in progress operation(s): ["create_snapshot_name_n1","volume_id_src1"]`)
	release()

	rel2, err := r.locker.TryLock(context.Background(), "create_snapshot_name_n1")
	if err != nil {
		t.Errorf("TryLock(create_snapshot_name_n1) = %v, want free after the aborted call", err)
		return
	}
	rel2()
}

type recorded struct {
	id string
	vc map[string]string
}

type recorder struct {
	mu   sync.Mutex
	sets []recorded
}

func (r *recorder) Set(_ context.Context, id string, vc map[string]string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sets = append(r.sets, recorded{id, vc})
	return nil
}

func TestPipelineRecorderCalls(t *testing.T) {
	node := &testNode{stage: func(context.Context, *csi.NodeStageVolumeRequest) (*csi.NodeStageVolumeResponse, error) {
		return &csi.NodeStageVolumeResponse{}, nil
	}}
	ctrl := &testController{createVolume: func(context.Context, *csi.CreateVolumeRequest) (*csi.CreateVolumeResponse, error) {
		return &csi.CreateVolumeResponse{Volume: &csi.Volume{VolumeId: "v2", VolumeContext: map[string]string{"c": "d"}}}, nil
	}}
	rec := &recorder{}
	r := start(t, Config{Controller: true, Node: true, VolumeContext: rec, Driver: testDriver{id: &testIdentity{}, ctrl: ctrl, node: node}})
	conn := r.conn(t)
	ctx := callCtx(t)

	if _, err := csi.NewNodeClient(conn).NodeStageVolume(ctx, &csi.NodeStageVolumeRequest{VolumeId: "v1", VolumeContext: map[string]string{"a": "b"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := csi.NewIdentityClient(conn).Probe(ctx, &csi.ProbeRequest{}); err != nil {
		t.Fatal(err)
	}
	if _, err := csi.NewControllerClient(conn).CreateVolume(ctx, &csi.CreateVolumeRequest{Name: "n"}); err != nil {
		t.Fatal(err)
	}

	rec.mu.Lock()
	defer rec.mu.Unlock()
	want := []recorded{{"v1", map[string]string{"a": "b"}}, {"v2", map[string]string{"c": "d"}}}
	if len(rec.sets) != len(want) {
		t.Fatalf("recorder saw %v, want %v", rec.sets, want)
	}
	for i, w := range want {
		g := rec.sets[i]
		if g.id != w.id || len(g.vc) != len(w.vc) || g.vc["a"] != w.vc["a"] || g.vc["c"] != w.vc["c"] {
			t.Errorf("recorder call %d = %v, want %v", i, g, w)
		}
	}
}

type failingRecorder struct{}

func (failingRecorder) Set(context.Context, string, map[string]string) error {
	return errors.New("cache down")
}

func TestPipelineRecorderErrorReturned(t *testing.T) {
	node := &testNode{stage: func(context.Context, *csi.NodeStageVolumeRequest) (*csi.NodeStageVolumeResponse, error) {
		t.Error("handler reached although the recorder failed")
		return &csi.NodeStageVolumeResponse{}, nil
	}}
	r := start(t, Config{Node: true, VolumeContext: failingRecorder{}, Driver: testDriver{id: &testIdentity{}, node: node}})
	_, err := csi.NewNodeClient(r.conn(t)).NodeStageVolume(callCtx(t), &csi.NodeStageVolumeRequest{VolumeId: "v1"})
	wantCode(t, "NodeStageVolume", err, codes.Internal, "cache down")
}

func TestPipelineNilRecorder(t *testing.T) {
	reached := make(chan string, 1)
	node := &testNode{stage: func(_ context.Context, req *csi.NodeStageVolumeRequest) (*csi.NodeStageVolumeResponse, error) {
		reached <- req.GetVolumeId()
		return &csi.NodeStageVolumeResponse{}, nil
	}}
	r := start(t, Config{Node: true, Driver: testDriver{id: &testIdentity{}, node: node}})
	if _, err := csi.NewNodeClient(r.conn(t)).NodeStageVolume(callCtx(t), &csi.NodeStageVolumeRequest{VolumeId: "v1"}); err != nil {
		t.Fatal(err)
	}
	if got := <-reached; got != "v1" {
		t.Errorf("handler volume id = %q, want v1", got)
	}
}
