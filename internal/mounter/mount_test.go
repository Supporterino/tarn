package mounter

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/Supporterino/tarn/internal/command"
	"github.com/Supporterino/tarn/internal/filesystem"
)

// logRecord is one record seen by recordHandler.
type logRecord struct {
	Level   slog.Level
	Message string
	Attrs   string
}

// recordHandler is a test slog.Handler that keeps every record, message unescaped.
type recordHandler struct {
	mu   *sync.Mutex
	recs *[]logRecord
}

func newRecordHandler() recordHandler { return recordHandler{mu: &sync.Mutex{}, recs: &[]logRecord{}} }

func (recordHandler) Enabled(context.Context, slog.Level) bool { return true }

func (h recordHandler) Handle(_ context.Context, r slog.Record) error {
	var attrs []string
	r.Attrs(func(a slog.Attr) bool {
		attrs = append(attrs, a.String())
		return true
	})
	h.mu.Lock()
	defer h.mu.Unlock()
	*h.recs = append(*h.recs, logRecord{r.Level, r.Message, strings.Join(attrs, " ")})
	return nil
}

func (h recordHandler) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h recordHandler) WithGroup(string) slog.Handler      { return h }

func (h recordHandler) records() []logRecord {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]logRecord(nil), *h.recs...)
}

// newRecordingMounter returns a Mounter over a strict ordered Fake whose log is captured.
func newRecordingMounter(t *testing.T) (*Mounter, *command.Fake, recordHandler) {
	t.Helper()
	fake := command.NewFake(t, command.Ordered())
	h := newRecordHandler()
	m := New(Options{
		Runner:     fake,
		Filesystem: filesystem.New(filesystem.Options{Runner: fake}),
		Logger:     slog.New(h),
	})
	return m, fake, h
}

func TestMount(t *testing.T) { // scenario: Stage mount
	m, fake, _ := newRecordingMounter(t)
	want := []string{"mount", "-t", "xfs", "-o", "defaults,nouuid", "/dev/sdb", "/stage"}
	fake.Expect(command.Expectation{Argv: want})
	opts := []string{"-t", "xfs", "-o", "defaults,nouuid"}
	if err := m.Mount(context.Background(), "/dev/sdb", "/stage", opts); err != nil {
		t.Fatalf("Mount() error = %v, want nil", err)
	}
	if diff := cmp.Diff([]string{"-t", "xfs", "-o", "defaults,nouuid"}, opts); diff != "" {
		t.Errorf("Mount() changed its options (-want +got):\n%s", diff)
	}
}

func TestBindMount(t *testing.T) { // scenario: Publish bind mount
	m, fake, _ := newRecordingMounter(t)
	fake.Expect(command.Expectation{Argv: []string{"mount", "--bind", "-o", "defaults,ro", "/stage", "/pod/vol"}})
	if err := m.BindMount(context.Background(), "/stage", "/pod/vol", []string{"-o", "defaults,ro"}); err != nil {
		t.Fatalf("BindMount() error = %v, want nil", err)
	}
}

func TestMountCommandLogging(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name    string
		opts    string
		wantLog string
	}{
		{ // scenario: CIFS password redacted
			"cifs password", "username=u,password=s3cr3t,vers=3.0",
			"executing mount command: mount -t cifs -o username=u,password=redacted,vers=3.0 //srv/share /mnt/s",
		},
		{ // scenario: Quoted and upper-case password
			"quoted upper-case password", `PASSWORD="a,b c",uid=0`,
			"executing mount command: mount -t cifs -o PASSWORD=redacted,uid=0 //srv/share /mnt/s",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m, fake, h := newRecordingMounter(t)
			fake.Expect(command.Expectation{Argv: []string{"mount", "-t", "cifs", "-o", tc.opts, "//srv/share", "/mnt/s"}})
			if err := m.Mount(ctx, "//srv/share", "/mnt/s", []string{"-t", "cifs", "-o", tc.opts}); err != nil {
				t.Fatalf("Mount() error = %v, want nil", err)
			}
			recs := h.records()
			if len(recs) != 1 || recs[0].Level != slog.LevelInfo || recs[0].Message != tc.wantLog {
				t.Errorf("Mount() log = %+v, want one info record %q", recs, tc.wantLog)
			}
			for _, r := range recs {
				if strings.Contains(r.Message+r.Attrs, "s3cr3t") || strings.Contains(r.Message+r.Attrs, "a,b c") {
					t.Errorf("Mount() log record %+v contains the password", r)
				}
			}
		})
	}
}

func TestMountErrorWithoutOptions(t *testing.T) { // scenario: Error text without options
	m, fake, _ := newRecordingMounter(t)
	fake.Expect(command.Expectation{
		Argv:   []string{"mount", "-t", "cifs", "-o", "username=u,password=s3cr3t,vers=3.0", "//srv/share", "/mnt/s"},
		Result: exit(32, "mount error(13): Permission denied"),
	})
	err := m.Mount(context.Background(), "//srv/share", "/mnt/s",
		[]string{"-t", "cifs", "-o", "username=u,password=s3cr3t,vers=3.0"})
	var ee *command.ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("Mount() error = %v, want *command.ExitError", err)
	}
	if !strings.Contains(err.Error(), "Permission denied") || strings.Contains(err.Error(), "s3cr3t") {
		t.Errorf("Mount() error = %q, want Permission denied without the password", err)
	}
}
