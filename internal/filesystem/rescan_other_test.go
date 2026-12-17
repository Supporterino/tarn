//go:build !linux

package filesystem

import (
	"context"
	"errors"
	"testing"
	"testing/fstest"

	"github.com/Supporterino/tarn/internal/command"
)

func TestRescanDeviceDefaultWriterUnsupported(t *testing.T) { // scenario: Default sysfs writer off Linux
	fake := command.NewFake(t, command.Ordered())
	fake.Expect(rescanCalls("/dev/sdb", "/dev/sdb")...)
	sys := fstest.MapFS{"block/sdb/device/rescan": &fstest.MapFile{}}
	f := New(Options{Runner: fake, Sys: sys})
	if err := f.RescanDevice(context.Background(), "/dev/sdb"); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("RescanDevice() error = %v, want ErrUnsupported", err)
	}
}
