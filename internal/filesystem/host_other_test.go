//go:build !linux

package filesystem

import (
	"errors"
	"os"
	"testing"

	"github.com/Supporterino/tarn/internal/command"
)

func TestNewHostUnsupportedOffLinux(t *testing.T) { // scenario: Unsupported off Linux
	f, err := NewHost(nil, command.Timeouts{}, os.LookupEnv)
	if f != nil || !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("NewHost() = %v, %v, want nil, ErrUnsupported", f, err)
	}
}

func TestDefaultsUnsupportedOffLinux(t *testing.T) {
	f := New(Options{Runner: command.NewFake(t)})
	if _, err := f.devFS(); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("devFS() error = %v, want ErrUnsupported", err)
	}
	if _, err := f.sysFS(); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("sysFS() error = %v, want ErrUnsupported", err)
	}
	if err := f.writeSys("block/sdb/device/rescan", []byte("1")); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("writeSys() error = %v, want ErrUnsupported", err)
	}
}
