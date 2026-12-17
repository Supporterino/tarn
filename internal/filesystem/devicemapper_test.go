package filesystem

import (
	"context"
	"io/fs"
	"testing"
	"testing/fstest"

	"github.com/google/go-cmp/cmp"

	"github.com/Supporterino/tarn/internal/command"
)

func dmTrees() (dev, sys fstest.MapFS) {
	dev = fstest.MapFS{
		"mapper/control": &fstest.MapFile{Mode: fs.ModeDevice | fs.ModeCharDevice},
		"mapper/mpatha":  &fstest.MapFile{Mode: fs.ModeSymlink, Data: []byte("../dm-0")},
	}
	sys = fstest.MapFS{
		"block/dm-0/slaves/sdb": &fstest.MapFile{Mode: fs.ModeSymlink, Data: []byte("../../sdb")},
		"block/dm-0/slaves/sdc": &fstest.MapFile{Mode: fs.ModeSymlink, Data: []byte("../../sdc")},
	}
	return dev, sys
}

func dmNew(t *testing.T, dev, sys fs.FS, e ...command.Expectation) *Filesystem {
	t.Helper()
	fake := command.NewFake(t, command.Ordered())
	fake.Expect(e...)
	return New(Options{Runner: fake, Dev: dev, Sys: sys})
}

func dmLsblkList(json string) command.Expectation {
	return command.Expectation{
		Argv:   []string{"lsblk", "-a", "-b", "-l", "-J", "-O"},
		Result: command.Result{Stdout: []byte(json)},
	}
}

const dmListJSON = `{"blockdevices":[{"name":"dm-0","kname":"dm-0","path":"/dev/dm-0"}]}`

func TestDeviceMapperMapFromInjectedTrees(t *testing.T) { // scenario: Map from injected trees
	ctx := context.Background()
	dev, sys := dmTrees()
	f := dmNew(t, dev, sys)
	got, err := f.GetAllDeviceMapperDevices(ctx)
	if want := []string{"/dev/dm-0"}; err != nil || cmp.Diff(want, got) != "" {
		t.Errorf("GetAllDeviceMapperDevices() = %v, %v, want %v, nil", got, err, want)
	}
	got, err = f.GetAllDeviceMapperSlaveDevices(ctx)
	if want := []string{"/dev/sdb", "/dev/sdc"}; err != nil || cmp.Diff(want, got) != "" {
		t.Errorf("GetAllDeviceMapperSlaveDevices() = %v, %v, want %v, nil", got, err, want)
	}
}

func TestDeviceMapperMapEdgeCases(t *testing.T) {
	ctx := context.Background()
	t.Run("no mapper directory", func(t *testing.T) {
		f := dmNew(t, fstest.MapFS{}, fstest.MapFS{})
		got, err := f.GetAllDeviceMapperDevices(ctx)
		if err != nil || len(got) != 0 {
			t.Errorf("GetAllDeviceMapperDevices() = %v, %v, want empty, nil", got, err)
		}
	})
	t.Run("missing slaves directory", func(t *testing.T) {
		dev, _ := dmTrees()
		f := dmNew(t, dev, fstest.MapFS{})
		got, err := f.GetAllDeviceMapperSlaveDevices(ctx)
		if err != nil || len(got) != 0 {
			t.Errorf("GetAllDeviceMapperSlaveDevices() = %v, %v, want empty, nil", got, err)
		}
	})
}

func TestGetDeviceMapperDeviceSlaves(t *testing.T) { // scenario: Slaves of one device
	dev, sys := dmTrees()
	f := dmNew(t, dev, sys,
		bdRealpath("/dev/mapper/mpatha", "/dev/dm-0"),
		bdLsblk("/dev/dm-0", dmListJSON))
	got, err := f.GetDeviceMapperDeviceSlaves(context.Background(), "/dev/mapper/mpatha")
	if want := []string{"/dev/sdb", "/dev/sdc"}; err != nil || cmp.Diff(want, got) != "" {
		t.Errorf("GetDeviceMapperDeviceSlaves() = %v, %v, want %v, nil", got, err, want)
	}
}

func TestGetDeviceMapperDeviceFromSlaves(t *testing.T) { // scenario: Match all and any
	dev, sys := dmTrees()
	tests := []struct {
		name     string
		slaves   []string
		matchAll bool
		want     string
	}{
		{"match any", []string{"/dev/sdb"}, false, "/dev/dm-0"},
		{"match all partial", []string{"/dev/sdb"}, true, ""},
		{"match all reordered", []string{"/dev/sdc", "/dev/sdb"}, true, "/dev/dm-0"},
		{"no common slave", []string{"/dev/sdz"}, false, ""},
		{"match all superset", []string{"/dev/sdb", "/dev/sdc", "/dev/sdd"}, true, ""},
		{"match any several", []string{"/dev/sdz", "/dev/sdc"}, false, "/dev/dm-0"},
		{"match all with a stranger", []string{"/dev/sdb", "/dev/sdz"}, true, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := dmNew(t, dev, sys)
			got, err := f.GetDeviceMapperDeviceFromSlaves(context.Background(), tc.slaves, tc.matchAll)
			if err != nil || got != tc.want {
				t.Errorf("GetDeviceMapperDeviceFromSlaves(%v, %v) = %q, %v, want %q, nil", tc.slaves, tc.matchAll, got, err, tc.want)
			}
		})
	}
}

func TestIsDeviceMapperDevice(t *testing.T) {
	ctx := context.Background()
	t.Run("dm device detected", func(t *testing.T) { // scenario: dm device detected
		f := dmNew(t, nil, nil,
			bdRealpath("/dev/mapper/mpatha", "/dev/dm-0"),
			dmLsblkList(dmListJSON),
			bdRealpath("/dev/mapper/mpatha", "/dev/dm-0"))
		if got, err := f.IsDeviceMapperDevice(ctx, "/dev/mapper/mpatha"); err != nil || !got {
			t.Errorf("IsDeviceMapperDevice() = %v, %v, want true, nil", got, err)
		}
	})
	t.Run("plain disk", func(t *testing.T) {
		f := dmNew(t, nil, nil,
			bdRealpath("/dev/sdb", "/dev/sdb"),
			dmLsblkList(dmListJSON),
			bdRealpath("/dev/sdb", "/dev/sdb"))
		if got, err := f.IsDeviceMapperDevice(ctx, "/dev/sdb"); err != nil || got {
			t.Errorf("IsDeviceMapperDevice() = %v, %v, want false, nil", got, err)
		}
	})
	t.Run("not a block device", func(t *testing.T) {
		f := dmNew(t, nil, nil)
		if got, err := f.IsDeviceMapperDevice(ctx, "server:/x"); err != nil || got {
			t.Errorf("IsDeviceMapperDevice() = %v, %v, want false, nil", got, err)
		}
	})
}
