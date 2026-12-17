package node

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"github.com/Masterminds/semver/v3"
	"github.com/container-storage-interface/spec/lib/go/csi"

	"github.com/Supporterino/tarn/internal/command"
	"github.com/Supporterino/tarn/internal/config"
	"github.com/Supporterino/tarn/internal/driver/base"
	"github.com/Supporterino/tarn/internal/filesystem"
	"github.com/Supporterino/tarn/internal/mounter"
)

// logRec is one log record seen by a capture: the level, the message and the formatted attrs.
type logRec struct {
	Level          slog.Level
	Message, Attrs string
}

// capture is a concurrency-safe slog.Handler that keeps every record.
type capture struct {
	mu   *sync.Mutex
	recs *[]logRec
}

func newCapture() *capture { return &capture{mu: &sync.Mutex{}, recs: &[]logRec{}} }

// Logger returns a logger that writes to c.
func (c *capture) Logger() *slog.Logger { return slog.New(c) }

func (*capture) Enabled(context.Context, slog.Level) bool { return true }

func (c *capture) Handle(_ context.Context, r slog.Record) error {
	var attrs []string
	r.Attrs(func(a slog.Attr) bool {
		attrs = append(attrs, a.String())
		return true
	})
	c.mu.Lock()
	defer c.mu.Unlock()
	*c.recs = append(*c.recs, logRec{r.Level, r.Message, strings.Join(attrs, " ")})
	return nil
}

func (c *capture) WithAttrs([]slog.Attr) slog.Handler { return c }
func (c *capture) WithGroup(string) slog.Handler      { return c }

// Records returns a copy of every record so far.
func (c *capture) Records() []logRec {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(*c.recs)
}

// Contains reports whether any record's message contains s.
func (c *capture) Contains(s string) bool {
	for _, r := range c.Records() {
		if strings.Contains(r.Message, s) {
			return true
		}
	}
	return false
}

// Warns returns the messages of the warn records.
func (c *capture) Warns() []string {
	var out []string
	for _, r := range c.Records() {
		if r.Level == slog.LevelWarn {
			out = append(out, r.Message)
		}
	}
	return out
}

// host is the real mounter and filesystem over one strict, ordered command.Fake: tests pin the
// exact argv of every host command.
type host struct {
	M    *mounter.Mounter
	FS   Filesystem
	Fake *command.Fake
	Log  *capture

	mu     sync.Mutex
	writes []string // sysfs writes, "name=data"
}

// newHost returns a host whose device and sysfs trees are empty (the platform defaults are
// unsupported on darwin). Each opt may change the filesystem options, for example to supply
// a sysfs tree.
func newHost(t *testing.T, opts ...func(*filesystem.Options)) *host {
	t.Helper()
	h := &host{Fake: command.NewFake(t, command.Ordered()), Log: newCapture()}
	fo := filesystem.Options{
		Runner: h.Fake,
		Dev:    fstest.MapFS{},
		Sys:    fstest.MapFS{},
		WriteSys: func(name string, data []byte) error {
			h.mu.Lock()
			defer h.mu.Unlock()
			h.writes = append(h.writes, name+"="+string(data))
			return nil
		},
		Logger: h.Log.Logger(),
	}
	for _, o := range opts {
		o(&fo)
	}
	fsys := filesystem.New(fo)
	h.M = mounter.New(mounter.Options{Runner: h.Fake, Filesystem: fsys, Logger: h.Log.Logger()})
	h.FS = HostFilesystem(fsys)
	return h
}

// SysWrites returns the sysfs writes the filesystem made, as "name=data".
func (h *host) SysWrites() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.writes)
}

// newTestBase loads yaml (default "driver: test") and returns a Base with the file driver node
// capabilities, the given --csi-version and environment. vcs may be nil.
func newTestBase(t *testing.T, yaml, version string, env map[string]string, vcs base.VolumeContextSource) *base.Base {
	t.Helper()
	if yaml == "" {
		yaml = "driver: test\n"
	}
	path := filepath.Join(t.TempDir(), "driver.yaml")
	if err := os.WriteFile(path, []byte(yaml), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(path, func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	b, err := base.New(cfg, base.Options{
		CSIVersion:   semver.MustParse(version),
		NodeDefaults: FileCapabilities(),
		LookupEnv: func(k string) (string, bool) {
			v, ok := env[k]
			return v, ok
		},
		VolumeContext: vcs,
	})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// stubAttacher is an Attacher that returns res and err.
type stubAttacher struct {
	name string
	res  StageResult
	err  error
}

func (a stubAttacher) Name() string { return a.name }

func (a stubAttacher) Stage(context.Context, *StageRequest) (StageResult, error) {
	return a.res, a.err
}

// newTestService builds a Service over h and b. By default every capability is valid, the
// logger is h's capture and the only attacher is a stub named nfs; mut may change the Options.
func newTestService(t *testing.T, h *host, b *base.Base, mut ...func(*Options)) *Service {
	t.Helper()
	o := Options{
		Base:               b,
		Mounter:            h.M,
		Filesystem:         h.FS,
		Attachers:          []Attacher{stubAttacher{name: "nfs"}},
		AssertCapabilities: func([]*csi.VolumeCapability, string) (bool, string) { return true, "" },
		Logger:             h.Log.Logger(),
	}
	for _, m := range mut {
		m(&o)
	}
	s, err := New(o)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// findmntTail is the fixed tail of every findmnt call the mounter makes.
var findmntTail = []string{"--output", "source,target,fstype,label,options", "-b", "-J", "--nofsroot"}

// notFound is findmnt's "nothing matches" result.
var notFound = command.Result{ExitCode: 1}

// findmntMountpoint expects "findmnt --mountpoint <path> <tail>".
func findmntMountpoint(path string, res command.Result) command.Expectation {
	return command.Expectation{Argv: append([]string{"findmnt", "--mountpoint", path}, findmntTail...), Result: res}
}

// findmntSourceAt expects "findmnt --source <src> --mountpoint <path> <tail>".
func findmntSourceAt(src, path string, res command.Result) command.Expectation {
	return command.Expectation{Argv: append([]string{"findmnt", "--source", src, "--mountpoint", path}, findmntTail...), Result: res}
}

// mountJSON is findmnt's JSON for one mount.
func mountJSON(source, target, fstype string) command.Result {
	return command.Result{Stdout: fmt.Appendf(nil,
		`{"filesystems":[{"source":%q,"target":%q,"fstype":%q,"label":null,"options":"rw"}]}`, source, target, fstype)}
}

// timedOut is an expectation for argv that fails with a command timeout.
func timedOut(argv ...string) command.Expectation {
	return command.Expectation{Argv: argv, Err: &command.ExitError{TimedOut: true, Err: command.ErrTimeout}}
}

// exit is a failed command result with the given exit code and stderr.
func exit(code int, stderr string) command.Result {
	return command.Result{ExitCode: code, Stderr: []byte(stderr)}
}

// lsblkJSON is lsblk's JSON for one device.
func lsblkJSON(path string, size int64, fstype, tran string) command.Result {
	dev := map[string]any{
		"name": filepath.Base(path), "kname": filepath.Base(path), "path": path,
		"type": "disk", "tran": tran, "fstype": fstype, "size": size,
	}
	b, err := json.Marshal(map[string]any{"blockdevices": []any{dev}})
	if err != nil {
		panic(err) // a map of scalars always marshals
	}
	return command.Result{Stdout: b}
}

// TestHelpers pins the argv the expectation builders produce against the real mounter and
// filesystem, so a later task that uses them fails here first when the argv drifts.
func TestHelpers(t *testing.T) {
	ctx := context.Background()
	t.Run("findmnt builders", func(t *testing.T) {
		h := newHost(t)
		h.Fake.Expect(
			findmntMountpoint("/stage", mountJSON("10.0.0.1:/export", "/stage", "nfs")),
			findmntMountpoint("/gone", notFound),
			findmntSourceAt("10.0.0.1:/export", "/stage", mountJSON("10.0.0.1:/export", "/stage", "nfs")),
			timedOut(append([]string{"findmnt", "--mountpoint", "/stale"}, findmntTail...)...),
		)
		if got, err := h.M.PathIsMounted(ctx, "/stage"); err != nil || !got {
			t.Errorf("PathIsMounted(/stage) = %v, %v, want true, nil", got, err)
		}
		if got, err := h.M.PathIsMounted(ctx, "/gone"); err != nil || got {
			t.Errorf("PathIsMounted(/gone) = %v, %v, want false, nil", got, err)
		}
		if got, err := h.M.DeviceIsMountedAtPath(ctx, "10.0.0.1:/export", "/stage"); err != nil || !got {
			t.Errorf("DeviceIsMountedAtPath() = %v, %v, want true, nil", got, err)
		}
		if _, err := h.M.PathIsMounted(ctx, "/stale"); !isTimeout(err) {
			t.Errorf("PathIsMounted(/stale) error = %v, want a timeout", err)
		}
	})
	t.Run("host options and sysfs recorder", func(t *testing.T) {
		sys := fstest.MapFS{"block/sdb/device/rescan": &fstest.MapFile{}}
		h := newHost(t, func(o *filesystem.Options) { o.Sys = sys })
		h.Fake.Expect(
			command.Expectation{Argv: []string{"realpath", "/dev/sdb"}, Result: command.Result{Stdout: []byte("/dev/sdb\n")}},
			command.Expectation{Argv: []string{"lsblk", "-a", "-b", "-l", "-J", "-O"}, Result: lsblkJSON("/dev/sdb", 1, "ext4", "iscsi")},
			command.Expectation{Argv: []string{"realpath", "/dev/sdb"}, Result: command.Result{Stdout: []byte("/dev/sdb\n")}},
		)
		if err := h.FS.RescanDevice(ctx, "/dev/sdb"); err != nil {
			t.Fatalf("RescanDevice() error = %v, want nil", err)
		}
		if got := h.SysWrites(); len(got) != 1 || got[0] != "block/sdb/device/rescan=1" {
			t.Errorf("SysWrites() = %v, want [block/sdb/device/rescan=1]", got)
		}
	})
	t.Run("capture", func(t *testing.T) {
		c := newCapture()
		c.Logger().Warn("detected stale mount")
		c.Logger().Info("hello", "k", "v")
		if !c.Contains("hello") || len(c.Warns()) != 1 || len(c.Records()) != 2 {
			t.Errorf("capture saw %v, want one warn and one info", c.Records())
		}
	})
}
