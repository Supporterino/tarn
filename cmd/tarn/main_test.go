package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	tests := []struct {
		name       string
		argv0      string
		args       []string
		wantCode   int
		wantStdout string
		wantStderr string
	}{
		{name: "version flag", argv0: "tarn", args: []string{"--version"}, wantCode: 0, wantStdout: "tarn "},
		{name: "compat name", argv0: "democratic-csi", args: []string{"--version"}, wantCode: 0, wantStdout: "(democratic-csi compatible)"},
		{name: "compat name on windows", argv0: "democratic-csi.exe", args: []string{"-v"}, wantCode: 0, wantStdout: "(democratic-csi compatible)"},
		{name: "no args", argv0: "tarn", args: nil, wantCode: 1, wantStderr: "not implemented"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := run(tc.argv0, tc.args, &stdout, &stderr)
			if code != tc.wantCode {
				t.Errorf("run(%q, %q) exit code = %d, want %d", tc.argv0, tc.args, code, tc.wantCode)
			}
			if !strings.Contains(stdout.String(), tc.wantStdout) {
				t.Errorf("run(%q, %q) stdout = %q, want it to contain %q", tc.argv0, tc.args, stdout.String(), tc.wantStdout)
			}
			if !strings.Contains(stderr.String(), tc.wantStderr) {
				t.Errorf("run(%q, %q) stderr = %q, want it to contain %q", tc.argv0, tc.args, stderr.String(), tc.wantStderr)
			}
		})
	}
	if s := versionLine("tarn"); strings.Contains(s, "compatible") {
		t.Errorf("versionLine(%q) = %q, want no compatibility suffix", "tarn", s)
	}
}
