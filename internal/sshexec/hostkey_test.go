package sshexec

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh/knownhosts"
)

func tcpAddr() net.Addr { return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 2222} }

func TestHostKeyCallbackAcceptAny(t *testing.T) {
	cb, err := hostKeyCallback(Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := cb("127.0.0.1:2222", tcpAddr(), newTestKeys(t).pub); err != nil {
		t.Errorf("accept-any callback = %v, want nil", err)
	}
}

func TestHostKeyCallbackHostKey(t *testing.T) {
	k, other := newTestKeys(t), newTestKeys(t)
	cb, err := hostKeyCallback(Options{HostKey: k.authorizedLine})
	if err != nil {
		t.Fatal(err)
	}
	if err := cb("127.0.0.1:2222", tcpAddr(), k.pub); err != nil {
		t.Errorf("callback with the pinned key = %v, want nil", err)
	}
	err = cb("127.0.0.1:2222", tcpAddr(), other.pub)
	if err == nil || !strings.Contains(err.Error(), "host key") {
		t.Errorf("callback with another key = %v, want an error containing %q", err, "host key")
	}
}

func TestHostKeyCallbackInvalidHostKey(t *testing.T) {
	_, err := hostKeyCallback(Options{HostKey: "not a key"})
	if err == nil || !strings.Contains(err.Error(), "sshConnection.hostKey") {
		t.Errorf("hostKeyCallback(invalid hostKey) = %v, want an error naming sshConnection.hostKey", err)
	}
}

func TestHostKeyCallbackKnownHosts(t *testing.T) {
	k, other := newTestKeys(t), newTestKeys(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "known_hosts")
	lines := knownhosts.Line([]string{knownhosts.Normalize("127.0.0.1:2222")}, k.pub) + "\n" +
		knownhosts.Line([]string{"example.org"}, k.pub) + "\n"
	if err := os.WriteFile(path, []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}
	cb, err := hostKeyCallback(Options{KnownHostsFile: path})
	if err != nil {
		t.Fatal(err)
	}
	if err := cb("127.0.0.1:2222", tcpAddr(), k.pub); err != nil {
		t.Errorf("known_hosts callback with the listed key = %v, want nil", err)
	}
	err = cb("127.0.0.1:2222", tcpAddr(), other.pub)
	if err == nil || !strings.Contains(err.Error(), "host key") {
		t.Errorf("known_hosts callback with another key = %v, want an error containing %q", err, "host key")
	}
	// A plain host entry matches port 22.
	if err := cb("example.org:22", &net.TCPAddr{IP: net.IPv4(192, 0, 2, 1), Port: 22}, k.pub); err != nil {
		t.Errorf("known_hosts callback for example.org:22 = %v, want nil", err)
	}
}

func TestHostKeyCallbackErrors(t *testing.T) {
	k := newTestKeys(t)
	t.Run("both settings", func(t *testing.T) { // scenario: Both host key settings
		_, err := hostKeyCallback(Options{HostKey: k.authorizedLine, KnownHostsFile: "/x"})
		if err == nil || !strings.Contains(err.Error(), "sshConnection.hostKey") || !strings.Contains(err.Error(), "sshConnection.knownHostsFile") {
			t.Errorf("hostKeyCallback(both) = %v, want an error naming both keys", err)
		}
	})
	t.Run("unreadable known_hosts", func(t *testing.T) {
		missing := filepath.Join(t.TempDir(), "missing")
		_, err := hostKeyCallback(Options{KnownHostsFile: missing})
		if err == nil || !strings.Contains(err.Error(), "sshConnection.knownHostsFile") || !strings.Contains(err.Error(), missing) {
			t.Errorf("hostKeyCallback(missing file) = %v, want an error naming the key and path", err)
		}
	})
}
