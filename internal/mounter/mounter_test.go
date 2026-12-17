package mounter

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/Supporterino/tarn/internal/command"
	"github.com/Supporterino/tarn/internal/filesystem"
)

// newTestMounter returns a Mounter over a strict ordered Fake, with a Filesystem over the same
// Fake so realpath and lsblk calls are scripted in sequence, and the buffer its log goes to.
func newTestMounter(t *testing.T, mut ...func(*Options)) (*Mounter, *command.Fake, *bytes.Buffer) {
	t.Helper()
	fake := command.NewFake(t, command.Ordered())
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, nil))
	o := Options{
		Runner:     fake,
		Filesystem: filesystem.New(filesystem.Options{Runner: fake}),
		Logger:     logger,
	}
	for _, f := range mut {
		f(&o)
	}
	return New(o), fake, &buf
}

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// findmntArgv returns the argv of a findmnt call with the common tail.
func findmntArgv(head ...string) []string {
	return append(append([]string{"findmnt"}, head...), "--output", findmntOutput, "-b", "-J", "--nofsroot")
}

func realpathExp(in, out string) command.Expectation {
	return command.Expectation{Argv: []string{"realpath", in}, Result: command.Result{Stdout: []byte(out + "\n")}}
}

func TestNewDefaults(t *testing.T) { // scenario: Defaults
	m, fake, _ := newTestMounter(t)
	fake.Expect(command.Expectation{
		Argv:   findmntArgv("--mountpoint", "/mnt/v"),
		Result: command.Result{Stdout: fixture(t, "findmnt-J-mountpoint.json")},
	})
	if ok, err := m.PathIsMounted(context.Background(), "/mnt/v"); err != nil || !ok {
		t.Fatalf("PathIsMounted() = %v, %v, want true, nil", ok, err)
	}
	want := []string{"findmnt", "--mountpoint", "/mnt/v", "--output", "source,target,fstype,label,options", "-b", "-J", "--nofsroot"}
	c := fake.Calls()[0].Cmd
	if got := append([]string{c.Name}, c.Args...); cmp.Diff(want, got) != "" {
		t.Errorf("argv = %v, want %v", got, want)
	}
	if c.Timeout != 30*time.Second || c.Sudo {
		t.Errorf("Timeout, Sudo = %v, %v, want 30s, false", c.Timeout, c.Sudo)
	}
}

func TestNewMountDefaultTimeoutEnv(t *testing.T) { // scenario: MOUNT_DEFAULT_TIMEOUT honoured
	env := func(k string) (string, bool) { return "5000", k == "MOUNT_DEFAULT_TIMEOUT" }
	m, fake, _ := newTestMounter(t, func(o *Options) { o.Timeout = command.LoadTimeouts(env, nil).Mount })
	fake.Expect(command.Expectation{Argv: findmntArgv("--mountpoint", "/mnt/v")})
	if _, err := m.PathIsMounted(context.Background(), "/mnt/v"); err != nil {
		t.Fatal(err)
	}
	if got := fake.Calls()[0].Cmd.Timeout; got != 5*time.Second {
		t.Errorf("Timeout = %v, want 5s", got)
	}
}

func TestNewPathsAndSudo(t *testing.T) {
	m, fake, _ := newTestMounter(t, func(o *Options) {
		o.Paths.Findmnt = "/usr/bin/findmnt"
		o.Sudo = true
	})
	fake.Expect(command.Expectation{Argv: append([]string{"/usr/bin/findmnt"}, findmntArgv("--mountpoint", "/mnt/v")[1:]...)})
	if _, err := m.PathIsMounted(context.Background(), "/mnt/v"); err != nil {
		t.Fatal(err)
	}
	if c := fake.Calls()[0].Cmd; c.Name != "/usr/bin/findmnt" || !c.Sudo {
		t.Errorf("Name, Sudo = %q, %v, want /usr/bin/findmnt, true", c.Name, c.Sudo)
	}
}

func TestNewFillsDefaultPaths(t *testing.T) {
	m := New(Options{Runner: command.NewFake(t)})
	want := Paths{Mount: "mount", Umount: "umount", Findmnt: "findmnt"}
	if m.o.Paths != want || m.o.Filesystem == nil {
		t.Errorf("New() paths, filesystem = %+v, %v, want %+v, non-nil", m.o.Paths, m.o.Filesystem, want)
	}
}

func TestRunRedactsAndNamesTargetOnly(t *testing.T) { // scenario: redacted log, errors without arguments
	m, fake, buf := newTestMounter(t)
	args := []string{"-o", "password=s3cr3t", "//srv/share", "/mnt/s"}
	fake.Expect(command.Expectation{
		Argv:   append([]string{"mount"}, args...),
		Result: command.Result{ExitCode: 32, Stderr: []byte("mount error\n")},
	})
	_, err := m.run(context.Background(), "mount", args, "/mnt/s")
	var ee *command.ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("run() error = %v, want *command.ExitError", err)
	}
	if strings.Contains(err.Error(), "s3cr3t") || !strings.Contains(err.Error(), "mounter: mount /mnt/s: ") {
		t.Errorf("run() error = %q, want program and target without secrets", err)
	}
	log := buf.String()
	if strings.Contains(log, "s3cr3t") || !strings.Contains(log, "executing mount command: mount -o password=redacted //srv/share /mnt/s") {
		t.Errorf("log = %q, want redacted command line", log)
	}
}
