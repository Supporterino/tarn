package filesystem

import (
	"context"
	"errors"
	"io/fs"
	"runtime"
	"testing"
	"testing/fstest"

	"github.com/google/go-cmp/cmp"

	"github.com/Supporterino/tarn/internal/command"
)

func holderLink(target string) *fstest.MapFile {
	return &fstest.MapFile{Mode: fs.ModeSymlink, Data: []byte(target)}
}

func TestGetDeviceHolders(t *testing.T) {
	sys := fstest.MapFS{
		"block/sdc/holders/dm-1": holderLink("../../dm-1"),
		"block/sde/holders/dm-1": holderLink("../../dm-1"),
		"block/sde/holders/dm-0": holderLink("../../dm-0"),
		"block/sdf/size":         &fstest.MapFile{Data: []byte("1\n")},

		"class/block/sdc2/holders/dm-2": holderLink("../../dm-2"),
		"class/block/sdc3/size":         &fstest.MapFile{Data: []byte("1\n")},
	}
	tests := []struct {
		name     string
		device   string
		realpath string
		want     []string
	}{
		{"held by a dm device", "/dev/sdc", "/dev/sdc", []string{"/dev/dm-1"}},
		{"no holders directory", "/dev/sdd", "/dev/sdd", nil},
		{"no holders entry", "/dev/sdf", "/dev/sdf", nil},
		{"realpath differs", "/dev/disk/by-path/x", "/dev/sdc", []string{"/dev/dm-1"}},
		{"Partition held by a dm device", "/dev/sdc2", "/dev/sdc2", []string{"/dev/dm-2"}},
		{"partition without holders", "/dev/sdc3", "/dev/sdc3", nil},
		{"two holders in directory order", "/dev/sde", "/dev/sde", []string{"/dev/dm-0", "/dev/dm-1"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) { // scenario: GetDeviceHolders
			f := dmNew(t, nil, sys, command.Expectation{
				Argv:   []string{"realpath", tc.device},
				Result: command.Result{Stdout: []byte(tc.realpath + "\n")},
			})
			got, err := f.GetDeviceHolders(context.Background(), tc.device)
			if err != nil {
				t.Fatalf("GetDeviceHolders(%q) error = %v", tc.device, err)
			}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("GetDeviceHolders(%q) (-want +got):\n%s", tc.device, diff)
			}
		})
	}
}

func TestGetDeviceHoldersRealpathError(t *testing.T) {
	boom := errors.New("boom")
	f := dmNew(t, nil, fstest.MapFS{}, command.Expectation{Argv: []string{"realpath", "/dev/sdc"}, Err: boom})
	got, err := f.GetDeviceHolders(context.Background(), "/dev/sdc")
	if !errors.Is(err, boom) || got != nil {
		t.Errorf("GetDeviceHolders(%q) = %v, %v, want nil, boom", "/dev/sdc", got, err)
	}
}

func TestGetDeviceHoldersDefaultTreeUnsupported(t *testing.T) {
	if runtime.GOOS == "linux" {
		t.Skip("the default sys tree exists on Linux")
	}
	f := New(Options{Runner: command.NewFake(t, command.Ordered())})
	got, err := f.GetDeviceHolders(context.Background(), "/dev/sdc")
	if !errors.Is(err, errors.ErrUnsupported) || got != nil {
		t.Errorf("GetDeviceHolders(%q) = %v, %v, want nil, ErrUnsupported", "/dev/sdc", got, err)
	}
}
