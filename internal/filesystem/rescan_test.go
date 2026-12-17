package filesystem

import (
	"context"
	"errors"
	"io/fs"
	"testing"
	"testing/fstest"

	"github.com/google/go-cmp/cmp"

	"github.com/Supporterino/tarn/internal/command"
)

type rescanWrite struct{ Name, Data string }

func rescanNew(t *testing.T, sys fs.FS, writes *[]rescanWrite, e ...command.Expectation) *Filesystem {
	t.Helper()
	fake := command.NewFake(t, command.Ordered())
	fake.Expect(e...)
	return New(Options{Runner: fake, Sys: sys, WriteSys: func(name string, data []byte) error {
		*writes = append(*writes, rescanWrite{name, string(data)})
		return nil
	}})
}

// rescanCalls scripts IsBlockDevice (realpath, lsblk list) and RescanDevice's own realpath.
func rescanCalls(dev, resolved string) []command.Expectation {
	return []command.Expectation{bdRealpath(dev, resolved), dmLsblkList(dmListJSON), bdRealpath(dev, resolved)}
}

func TestRescanDevice(t *testing.T) {
	ctx := context.Background()
	rescanFile := fstest.MapFS{"block/sdb/device/rescan": &fstest.MapFile{}}

	t.Run("multipath device", func(t *testing.T) { // scenario: Multipath device
		var writes []rescanWrite
		e := append(rescanCalls("/dev/mapper/mpatha", "/dev/dm-0"),
			command.Expectation{Argv: []string{"multipath", "-r", "/dev/mapper/mpatha"}})
		f := rescanNew(t, fstest.MapFS{}, &writes, e...)
		if err := f.RescanDevice(ctx, "/dev/mapper/mpatha"); err != nil {
			t.Errorf("RescanDevice() error = %v, want nil", err)
		}
		if len(writes) != 0 {
			t.Errorf("RescanDevice() wrote %v, want no sysfs write", writes)
		}
	})
	t.Run("SCSI disk", func(t *testing.T) { // scenario: SCSI disk
		var writes []rescanWrite
		f := rescanNew(t, rescanFile, &writes, rescanCalls("/dev/sdb", "/dev/sdb")...)
		if err := f.RescanDevice(ctx, "/dev/sdb"); err != nil {
			t.Errorf("RescanDevice() error = %v, want nil", err)
		}
		want := []rescanWrite{{"block/sdb/device/rescan", "1"}}
		if diff := cmp.Diff(want, writes); diff != "" {
			t.Errorf("RescanDevice() writes (-want +got):\n%s", diff)
		}
	})
	t.Run("node-local device ignored", func(t *testing.T) { // scenario: Node-local device ignored
		var writes []rescanWrite
		f := rescanNew(t, fstest.MapFS{}, &writes, rescanCalls("/dev/sdb", "/dev/sdb")...)
		if err := f.RescanDevice(ctx, "/dev/sdb"); err != nil || len(writes) != 0 {
			t.Errorf("RescanDevice() = %v, writes %v, want nil, none", err, writes)
		}
	})
	t.Run("not a block device", func(t *testing.T) { // scenario: Not a block device
		var writes []rescanWrite
		f := rescanNew(t, fstest.MapFS{}, &writes)
		err := f.RescanDevice(ctx, "server:/x")
		if want := "cannot rescan device server:/x because it is not a block device"; err == nil || err.Error() != want {
			t.Errorf("RescanDevice() error = %v, want %q", err, want)
		}
	})
	t.Run("write error wrapped", func(t *testing.T) {
		boom := errors.New("boom")
		fake := command.NewFake(t, command.Ordered())
		fake.Expect(rescanCalls("/dev/sdb", "/dev/sdb")...)
		f := New(Options{Runner: fake, Sys: rescanFile, WriteSys: func(string, []byte) error { return boom }})
		if err := f.RescanDevice(ctx, "/dev/sdb"); !errors.Is(err, boom) {
			t.Errorf("RescanDevice() error = %v, want wrapping boom", err)
		}
	})
}
