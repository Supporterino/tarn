package command

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
)

func TestLoadTimeouts(t *testing.T) {
	defaults := Timeouts{
		Mount: 30 * time.Second, ISCSI: 30 * time.Second, NVMeoF: 30 * time.Second,
		Restic: 90 * time.Second, Kopia: 90 * time.Second,
	}
	with := func(f func(*Timeouts)) Timeouts {
		d := defaults
		f(&d)
		return d
	}
	tests := []struct {
		name     string
		env      map[string]string
		want     Timeouts
		wantWarn []string
	}{
		{name: "scenario: Nothing set", want: defaults},
		{
			name: "scenario: Valid values",
			env:  map[string]string{"ISCSI_DEFAULT_TIMEOUT": "45000", "FILESYSTEM_DEFAULT_TIMEOUT": "120000"},
			want: with(func(d *Timeouts) { d.ISCSI = 45 * time.Second; d.Filesystem = 120 * time.Second }),
		},
		{
			name:     "scenario: Invalid value is logged and ignored (mount js DefaultTimeout invalid unit)",
			env:      map[string]string{"MOUNT_DEFAULT_TIMEOUT": "30s"},
			want:     defaults,
			wantWarn: []string{"invalid MOUNT_DEFAULT_TIMEOUT set: 30s"},
		},
		{name: "scenario: Zero keeps the default", env: map[string]string{"KOPIA_DEFAULT_TIMEOUT": "0"}, want: defaults},
		{name: "empty value keeps default silently", env: map[string]string{"RESTIC_DEFAULT_TIMEOUT": ""}, want: defaults},
		{
			name:     "overflow is invalid",
			env:      map[string]string{"NVMEOF_DEFAULT_TIMEOUT": "99999999999999999999"},
			want:     defaults,
			wantWarn: []string{"invalid NVMEOF_DEFAULT_TIMEOUT set: 99999999999999999999"},
		},
		{
			name:     "duration overflow is invalid",
			env:      map[string]string{"NVMEOF_DEFAULT_TIMEOUT": "9223372036854775807"},
			want:     defaults,
			wantWarn: []string{"invalid NVMEOF_DEFAULT_TIMEOUT set: 9223372036854775807"},
		},
		{
			name:     "sign is invalid",
			env:      map[string]string{"MOUNT_DEFAULT_TIMEOUT": "+5"},
			want:     defaults,
			wantWarn: []string{"invalid MOUNT_DEFAULT_TIMEOUT set: +5"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			logger := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
			lookup := func(k string) (string, bool) { v, ok := tc.env[k]; return v, ok }
			got := LoadTimeouts(lookup, logger)
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("LoadTimeouts() mismatch (-want +got):\n%s", diff)
			}
			var warns []string
			dec := json.NewDecoder(&buf)
			for dec.More() {
				var rec struct{ Level, Msg string }
				if err := dec.Decode(&rec); err != nil {
					t.Fatalf("decode log record: %v", err)
				}
				if rec.Level != "WARN" {
					t.Errorf("LoadTimeouts() logged level %q, want WARN", rec.Level)
				}
				warns = append(warns, rec.Msg)
			}
			if diff := cmp.Diff(tc.wantWarn, warns); diff != "" {
				t.Errorf("LoadTimeouts() warnings mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestLoadTimeouts_nilLogger(t *testing.T) {
	got := LoadTimeouts(func(string) (string, bool) { return "x", true }, nil)
	if got.Mount != 30*time.Second {
		t.Errorf("LoadTimeouts(invalid, nil logger).Mount = %v, want 30s", got.Mount)
	}
}
