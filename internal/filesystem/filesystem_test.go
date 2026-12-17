package filesystem

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Supporterino/tarn/internal/command"
)

func TestFilesystemNoTimeoutByDefault(t *testing.T) { // scenario: No timeout by default
	fake := command.NewFake(t)
	fake.Expect(command.Expectation{Argv: []string{"realpath", "/dev/sdb"}, Result: command.Result{Stdout: []byte("/dev/sdb\n")}})
	f := New(Options{Runner: fake})
	if _, err := f.Realpath(context.Background(), "/dev/sdb"); err != nil {
		t.Fatalf("Realpath: %v", err)
	}
	c := fake.Calls()[0].Cmd
	if c.Timeout != -1 || c.Sudo {
		t.Errorf("Cmd{Timeout: %v, Sudo: %v}, want Timeout -1, Sudo false", c.Timeout, c.Sudo)
	}
}

func TestFilesystemTimeoutApplied(t *testing.T) { // scenario: FILESYSTEM_DEFAULT_TIMEOUT applied
	fake := command.NewFake(t)
	fake.Expect(command.Expectation{Argv: []string{"realpath", "/dev/sdb"}})
	f := New(Options{Runner: fake, Timeout: 5 * time.Second, Sudo: true})
	if _, err := f.Realpath(context.Background(), "/dev/sdb"); err != nil {
		t.Fatalf("Realpath: %v", err)
	}
	c := fake.Calls()[0].Cmd
	if c.Timeout != 5*time.Second || !c.Sudo {
		t.Errorf("Cmd{Timeout: %v, Sudo: %v}, want Timeout 5s, Sudo true", c.Timeout, c.Sudo)
	}
}

func TestFilesystemCommandLoggedAndErrorUnwrappable(t *testing.T) { // scenario: Command logged and error unwrappable
	fake := command.NewFake(t)
	fake.Expect(command.Expectation{
		Argv:   []string{"mkdir", "-p", "/stage/x"},
		Result: command.Result{Stderr: []byte("mkdir failed\n"), ExitCode: 1},
	})
	var buf bytes.Buffer
	f := New(Options{Runner: fake, Logger: slog.New(slog.NewTextHandler(&buf, nil))})
	err := f.Mkdir(context.Background(), "/stage/x", []string{"-p"})
	if err == nil {
		t.Fatal("Mkdir error = nil, want error")
	}
	var ee *command.ExitError
	if !errors.As(err, &ee) || ee.Result.ExitCode != 1 {
		t.Errorf("Mkdir error = %v, want *command.ExitError with exit code 1", err)
	}
	for _, want := range []string{"mkdir failed (exit code 1)", "mkdir"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("Mkdir error = %q, want it to contain %q", err, want)
		}
	}
	log := buf.String()
	if !strings.Contains(log, "level=INFO") || !strings.Contains(log, "executing filesystem command: mkdir -p /stage/x") {
		t.Errorf("log = %q, want INFO line %q", log, "executing filesystem command: mkdir -p /stage/x")
	}
}

func TestRunStdinNotLogged(t *testing.T) {
	fake := command.NewFake(t)
	in := "secret-input"
	fake.Expect(command.Expectation{Argv: []string{"tool"}, Stdin: &in})
	var buf bytes.Buffer
	f := New(Options{Runner: fake, Logger: slog.New(slog.NewTextHandler(&buf, nil))})
	if _, err := f.run(context.Background(), "tool", nil, in); err != nil {
		t.Fatalf("run: %v", err)
	}
	if strings.Contains(buf.String(), in) {
		t.Errorf("log = %q, must not contain stdin", buf.String())
	}
	if !strings.Contains(buf.String(), `msg="executing filesystem command: tool"`) {
		t.Errorf("log = %q, want command without trailing space", buf.String())
	}
}

func TestDetectionStrategyFromEnv(t *testing.T) { // scenario: Default and explicit
	tests := []struct {
		name string
		env  map[string]string
		want string
	}{
		{"unset", nil, "lsblk"},
		{"empty", map[string]string{"FILESYSTEM_TYPE_DETECTION_STRATEGY": ""}, "lsblk"},
		{"explicit", map[string]string{"FILESYSTEM_TYPE_DETECTION_STRATEGY": "blkid"}, "blkid"},
		{"unknown kept", map[string]string{"FILESYSTEM_TYPE_DETECTION_STRATEGY": "other"}, "other"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			lookup := func(k string) (string, bool) { v, ok := tc.env[k]; return v, ok }
			if got := DetectionStrategyFromEnv(lookup); got != tc.want {
				t.Errorf("DetectionStrategyFromEnv() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestStrategyDefault(t *testing.T) {
	if got := New(Options{}).strategy(); got != "lsblk" {
		t.Errorf("strategy() = %q, want lsblk", got)
	}
	if got := New(Options{DetectionStrategy: "blkid"}).strategy(); got != "blkid" {
		t.Errorf("strategy() = %q, want blkid", got)
	}
}

func TestOptionsOverrideHostDefaults(t *testing.T) {
	dev, sys := fstest.MapFS{"d": {}}, fstest.MapFS{"s": {}}
	var gotName string
	var gotData []byte
	f := New(Options{Dev: dev, Sys: sys, WriteSys: func(name string, data []byte) error {
		gotName, gotData = name, data
		return nil
	}})
	if d, err := f.devFS(); err != nil || !reflect.DeepEqual(d, fs.FS(dev)) {
		t.Errorf("devFS() = %v, %v, want the option", d, err)
	}
	if s, err := f.sysFS(); err != nil || !reflect.DeepEqual(s, fs.FS(sys)) {
		t.Errorf("sysFS() = %v, %v, want the option", s, err)
	}
	if err := f.writeSys("block/sdb/device/rescan", []byte("1")); err != nil {
		t.Fatalf("writeSys: %v", err)
	}
	if gotName != "block/sdb/device/rescan" || string(gotData) != "1" {
		t.Errorf("WriteSys got (%q, %q), want (block/sdb/device/rescan, 1)", gotName, gotData)
	}
}

func TestNewHost(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("see host_other_test.go")
	}
	lookup := func(string) (string, bool) { return "blkid", true }
	f, err := NewHost(nil, command.Timeouts{Filesystem: time.Second}, lookup)
	if err != nil || f == nil {
		t.Fatalf("NewHost() = %v, %v, want a Filesystem", f, err)
	}
	if f.strategy() != "blkid" || f.o.Timeout != time.Second {
		t.Errorf("NewHost() strategy %q timeout %v, want blkid 1s", f.strategy(), f.o.Timeout)
	}
	if _, err := f.devFS(); err != nil {
		t.Errorf("devFS() error = %v", err)
	}
	if _, err := f.sysFS(); err != nil {
		t.Errorf("sysFS() error = %v", err)
	}
}
