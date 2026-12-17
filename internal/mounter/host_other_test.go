//go:build !linux

package mounter

import (
	"errors"
	"testing"

	"github.com/Supporterino/tarn/internal/command"
)

func TestNewHostUnsupportedOffLinux(t *testing.T) { // scenario: Unsupported off Linux
	m, err := NewHost(nil, command.Timeouts{}, nil)
	if m != nil || !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("NewHost() = %v, %v, want nil, ErrUnsupported", m, err)
	}
}
