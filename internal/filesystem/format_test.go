package filesystem

import (
	"context"
	"slices"
	"testing"

	"github.com/Supporterino/tarn/internal/command"
)

func TestFormatOptions(t *testing.T) { // scenario: Upstream default format options
	tests := []struct {
		name, fs string
		in, want []string
	}{
		{"ext4 with custom options", "ext4", []string{"-E", "nodiscard"}, []string{"-m", "0", "-E", "nodiscard"}},
		{"ext3", "ext3", nil, []string{"-m", "0"}},
		{"ext4dev", "ext4dev", nil, []string{"-m", "0"}},
		{"xfs", "xfs", []string{"-K"}, []string{"-K"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			in := slices.Clone(tc.in)
			if got := FormatOptions(tc.fs, tc.in); !slices.Equal(got, tc.want) {
				t.Errorf("FormatOptions(%q, %q) = %q, want %q", tc.fs, tc.in, got, tc.want)
			}
			if !slices.Equal(in, tc.in) {
				t.Errorf("FormatOptions(%q, %q) changed its input to %q", tc.fs, in, tc.in)
			}
		})
	}
	t.Run("result does not alias input", func(t *testing.T) {
		in := make([]string, 1, 8)
		in[0] = "-K"
		got := FormatOptions("xfs", in)
		_ = append(got, "x")
		if full := in[:2]; full[1] != "" {
			t.Errorf("FormatOptions aliased its input: %q", full)
		}
	})
}

func fmtRun(t *testing.T, call func(*Filesystem) error, e ...command.Expectation) error {
	t.Helper()
	return call(bdNew(t, "", e...))
}

func TestFormatDevice(t *testing.T) { // scenario: FormatDevice
	ctx := context.Background()
	t.Run("ext4 with config options", func(t *testing.T) {
		err := fmtRun(t, func(f *Filesystem) error {
			return f.FormatDevice(ctx, "/dev/sdb", "ext4", FormatOptions("ext4", []string{"-E", "nodiscard"}))
		}, command.Expectation{Argv: []string{"mkfs.ext4", "-m", "0", "-E", "nodiscard", "/dev/sdb"}})
		if err != nil {
			t.Errorf("FormatDevice(ext4) error = %v, want nil", err)
		}
	})
	t.Run("vfat", func(t *testing.T) {
		err := fmtRun(t, func(f *Filesystem) error {
			return f.FormatDevice(ctx, "/dev/sdb", "vfat", nil)
		}, command.Expectation{Argv: []string{"mkfs.vfat", "-I", "/dev/sdb"}})
		if err != nil {
			t.Errorf("FormatDevice(vfat) error = %v, want nil", err)
		}
	})
	t.Run("failure", func(t *testing.T) {
		err := fmtRun(t, func(f *Filesystem) error {
			return f.FormatDevice(ctx, "/dev/sdb", "xfs", nil)
		}, command.Expectation{Argv: []string{"mkfs.xfs", "/dev/sdb"}, Result: command.Result{ExitCode: 1}})
		if err == nil {
			t.Error("FormatDevice(xfs) error = nil, want error")
		}
	})
}
