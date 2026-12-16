package sshexec

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"

	"github.com/Supporterino/tarn/internal/command"
)

func newECDSASigner(t *testing.T) ssh.Signer {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	s, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func newRSASigner(t *testing.T) ssh.Signer {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	s, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestHostKeyAlgorithms(t *testing.T) {
	ed, ec, rk := newSigner(t).PublicKey(), newECDSASigner(t).PublicKey(), newRSASigner(t).PublicKey()
	path := filepath.Join(t.TempDir(), "known_hosts")
	host := "127.0.0.1:2222"
	lines := knownhosts.Line([]string{knownhosts.Normalize(host)}, rk) + "\n" +
		knownhosts.Line([]string{knownhosts.Normalize(host)}, ed) + "\n" +
		knownhosts.Line([]string{"example.org"}, ec) + "\n"
	if err := os.WriteFile(path, []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}
	rsaAlgs := []string{ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256, ssh.KeyAlgoRSA}
	tests := []struct {
		name string
		o    Options
		addr string
		want []string
	}{
		{"nothing pinned", Options{}, host, nil},
		{"hostKey ed25519", Options{HostKey: string(ssh.MarshalAuthorizedKey(ed))}, host, []string{ssh.KeyAlgoED25519}},
		{"hostKey ecdsa", Options{HostKey: string(ssh.MarshalAuthorizedKey(ec))}, host, []string{ssh.KeyAlgoECDSA256}},
		{"hostKey rsa", Options{HostKey: string(ssh.MarshalAuthorizedKey(rk))}, host, rsaAlgs},
		{"known_hosts rsa and ed25519", Options{KnownHostsFile: path}, host, append(slices.Clone(rsaAlgs), ssh.KeyAlgoED25519)},
		{"known_hosts other host", Options{KnownHostsFile: path}, "example.org:22", []string{ssh.KeyAlgoECDSA256}},
		{"known_hosts unknown host", Options{KnownHostsFile: path}, "unknown.test:22", nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cb, err := hostKeyCallback(tc.o)
			if err != nil {
				t.Fatal(err)
			}
			if got := hostKeyAlgorithms(tc.o, cb, tc.addr); !slices.Equal(got, tc.want) {
				t.Errorf("hostKeyAlgorithms(%q) = %v, want %v", tc.addr, got, tc.want)
			}
		})
	}
}

// scenario: Pinned key matches; known_hosts, on a server that holds an ecdsa and an ed25519 host key.
func TestHostKeyPolicyTwoKeyServer(t *testing.T) {
	ed, ec := newSigner(t), newECDSASigner(t)
	srv := newTestServer(t, withHostKey(ed), withExtraHostKeys(ec))
	addr := knownhosts.Normalize(net.JoinHostPort(srv.Host(), strconv.Itoa(srv.Port())))
	for name, key := range map[string]ssh.PublicKey{"ed25519": ed.PublicKey(), "ecdsa": ec.PublicKey()} {
		t.Run("hostKey "+name, func(t *testing.T) {
			o := srv.options()
			o.HostKey = string(ssh.MarshalAuthorizedKey(key))
			mustRun(t, newClient(t, o, Deps{}), command.Cmd{Name: "echo"})
		})
		t.Run("known_hosts "+name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "known_hosts")
			if err := os.WriteFile(p, []byte(knownhosts.Line([]string{addr}, key)+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			o := srv.options()
			o.KnownHostsFile = p
			mustRun(t, newClient(t, o, Deps{}), command.Cmd{Name: "echo"})
		})
	}
}
