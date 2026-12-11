package main

import (
	"bytes"
	"os"
	"strings"
	"syscall"
	"testing"

	"go.uber.org/goleak"
)

// warnRecords returns the indexes of the warn records in recs.
func warnRecords(recs []map[string]any) []int {
	var out []int
	for i, r := range recs {
		if r["level"] == "warn" {
			out = append(out, i)
		}
	}
	return out
}

// lockBackendOf returns the lock_backend attribute of the single start-up record.
func lockBackendOf(t *testing.T, stdout string) string {
	t.Helper()
	recs := startRecords(t, stdout)
	if len(recs) != 1 {
		t.Fatalf("start-up records = %d, want 1; stdout = %q", len(recs), stdout)
	}
	msg, _ := recs[0]["message"].(string)
	if !strings.HasSuffix(msg, ", lock-backend: memory") {
		t.Errorf("start-up message = %q, want suffix %q", msg, ", lock-backend: memory")
	}
	b, _ := recs[0]["lock_backend"].(string)
	return b
}

func TestRunLockBackend(t *testing.T) {
	tests := []struct {
		name     string
		modes    []string
		environ  []string
		wantWarn bool
	}{
		{name: "Auto outside a cluster warns in controller mode", wantWarn: true},
		{name: "Node-only mode has no warning", modes: []string{"node"}},
		{name: "Explicit memory has no warning", environ: []string{"TARN_LOCK_BACKEND=memory"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			r := serve(t, "tarn", f.args(tc.modes), tc.environ, f.sock, syscall.SIGTERM, nil)
			if got := lockBackendOf(t, r.stdout); got != "memory" {
				t.Errorf("lock_backend = %q, want memory", got)
			}
			recs := records(t, r.stdout)
			warns := warnRecords(recs)
			if !tc.wantWarn {
				if len(warns) != 0 {
					t.Errorf("warn records = %d, want 0; stdout = %q", len(warns), r.stdout)
				}
				return
			}
			if len(warns) != 1 {
				t.Fatalf("warn records = %d, want 1; stdout = %q", len(warns), r.stdout)
			}
			msg, _ := recs[warns[0]]["message"].(string)
			if !strings.Contains(msg, "running more than one controller replica is unsafe") {
				t.Errorf("warn message = %q, want the replica warning", msg)
			}
			if start := messageIndexes(recs, "starting csi server"); len(start) != 1 || warns[0] > start[0] {
				t.Errorf("warn record at %d, start-up at %v, want the warning first", warns[0], start)
			}
		})
	}
}

func TestRunLockBackendExits(t *testing.T) {
	t.Run("Kubernetes outside a cluster exits 1", func(t *testing.T) {
		f := newFixture(t)
		var o, e bytes.Buffer
		code := runWith("tarn", f.args(nil), []string{"TARN_LOCK_BACKEND=kubernetes"}, &o, &e, newIdentityDriver, make(chan os.Signal))
		if code != 1 {
			t.Errorf("runWith(kubernetes outside a cluster) exit code = %d, want 1", code)
		}
		out := e.String()
		if strings.Count(out, "\n") != 1 || !strings.Contains(out, `operation lock backend "kubernetes"`) {
			t.Errorf("runWith(kubernetes outside a cluster) stderr = %q, want one line naming the backend", out)
		}
		if recs := startRecords(t, o.String()); len(recs) != 0 {
			t.Errorf("start-up records = %d, want 0", len(recs))
		}
	})

	t.Run("Invalid config backend exits 1", func(t *testing.T) {
		f := newFixture(t)
		cfg := "driver: nfs-client\ntarn:\n  controller:\n    locking:\n      backend: etcd\n"
		if err := os.WriteFile(f.file, []byte(cfg), 0o600); err != nil {
			t.Fatalf("write config: %v", err)
		}
		var o, e bytes.Buffer
		code := runWith("tarn", f.args(nil), nil, &o, &e, newIdentityDriver, make(chan os.Signal))
		if code != 1 {
			t.Errorf("runWith(invalid backend) exit code = %d, want 1", code)
		}
		want := "invalid tarn.controller.locking.backend \"etcd\" (choices: auto, memory, kubernetes)\n"
		if e.String() != want {
			t.Errorf("runWith(invalid backend) stderr = %q, want %q", e.String(), want)
		}
		if recs := startRecords(t, o.String()); len(recs) != 0 {
			t.Errorf("start-up records = %d, want 0", len(recs))
		}
	})
}

func TestRunLockerClosedOnShutdown(t *testing.T) {
	t.Run("Close after signal", func(t *testing.T) {
		opt := goleak.IgnoreCurrent()
		f := newFixture(t)
		r := serve(t, "tarn", f.args(nil), nil, f.sock, syscall.SIGTERM, nil)
		if r.code != 15 {
			t.Errorf("runWith(SIGTERM) exit code = %d, want 15", r.code)
		}
		goleak.VerifyNone(t, opt)
	})
}
