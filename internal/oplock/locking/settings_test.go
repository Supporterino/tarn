package locking

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/Supporterino/tarn/internal/config"
	"github.com/Supporterino/tarn/internal/oplock"
)

func loadConfig(t *testing.T, yaml string) *config.Config {
	t.Helper()
	path := filepath.Join(t.TempDir(), "driver.yaml")
	if err := os.WriteFile(path, []byte(yaml), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(path, func(string) string { return "" })
	if err != nil {
		t.Fatalf("config.Load() error = %v", err)
	}
	return cfg
}

func lockingYAML(body string) string {
	return "driver: nfs-client\ntarn:\n  controller:\n    locking:\n" + body
}

func TestLoadSettings(t *testing.T) {
	tests := []struct {
		name string // scenario names from the lock-backend-selection spec
		yaml string
		env  string
		want Settings
	}{
		{
			name: "defaults",
			yaml: "driver: nfs-client\n",
			want: Settings{oplock.BackendAuto, 60 * time.Second, 15 * time.Second, 10 * time.Second},
		},
		{
			name: "config values",
			yaml: lockingYAML("      backend: kubernetes\n      leaseDurationSeconds: 30\n      renewIntervalSeconds: \"5\"\n      maxClockSkewSeconds: 0\n"),
			want: Settings{oplock.BackendKubernetes, 30 * time.Second, 5 * time.Second, 0},
		},
		{
			name: "environment wins",
			yaml: lockingYAML("      backend: kubernetes\n"),
			env:  "memory",
			want: Settings{oplock.BackendMemory, 60 * time.Second, 15 * time.Second, 10 * time.Second},
		},
		{
			name: "null counts as unset",
			yaml: lockingYAML("      backend: null\n      leaseDurationSeconds: null\n"),
			want: Settings{oplock.BackendAuto, 60 * time.Second, 15 * time.Second, 10 * time.Second},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := LoadSettings(loadConfig(t, tc.yaml), tc.env)
			if err != nil {
				t.Fatalf("LoadSettings() error = %v", err)
			}
			if d := cmp.Diff(tc.want, got); d != "" {
				t.Errorf("LoadSettings() mismatch (-want +got):\n%s", d)
			}
		})
	}
}

func TestLoadSettingsInvalid(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		exact   string
		wantKey string
	}{
		{
			name:  "bad backend",
			body:  "      backend: etcd\n",
			exact: `invalid tarn.controller.locking.backend "etcd" (choices: auto, memory, kubernetes)`,
		},
		{
			name:    "renew interval too long",
			body:    "      leaseDurationSeconds: 10\n      renewIntervalSeconds: 10\n",
			wantKey: "tarn.controller.locking.renewIntervalSeconds",
		},
		{
			name:    "non-integer duration",
			body:    "      leaseDurationSeconds: abc\n",
			wantKey: "tarn.controller.locking.leaseDurationSeconds",
		},
		{
			name:    "duration above 32 bits",
			body:    "      leaseDurationSeconds: 2147483648\n",
			wantKey: "tarn.controller.locking.leaseDurationSeconds",
		},
		{
			name:    "zero duration",
			body:    "      leaseDurationSeconds: 0\n",
			wantKey: "tarn.controller.locking.leaseDurationSeconds",
		},
		{
			name:    "fractional renew interval",
			body:    "      renewIntervalSeconds: 1.5\n",
			wantKey: "tarn.controller.locking.renewIntervalSeconds",
		},
		{
			name:    "negative skew",
			body:    "      maxClockSkewSeconds: -1\n",
			wantKey: "tarn.controller.locking.maxClockSkewSeconds",
		},
		{
			name:    "non-integer skew",
			body:    "      maxClockSkewSeconds: 2.5\n",
			wantKey: "tarn.controller.locking.maxClockSkewSeconds",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := LoadSettings(loadConfig(t, lockingYAML(tc.body)), "")
			if err == nil {
				t.Fatal("LoadSettings() error = nil, want error")
			}
			if tc.exact != "" && err.Error() != tc.exact {
				t.Errorf("LoadSettings() error = %q, want %q", err, tc.exact)
			}
			if tc.wantKey != "" && !strings.Contains(err.Error(), tc.wantKey) {
				t.Errorf("LoadSettings() error = %q, want it to name %q", err, tc.wantKey)
			}
		})
	}
}
