package sshexec

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

// testKeys holds one ed25519 key in the forms the tests need; nothing is committed.
type testKeys struct {
	plainPEM, encryptedPEM string // passphrase "pp"
	pub                    ssh.PublicKey
	authorizedLine         string
}

func newTestKeys(t *testing.T) testKeys {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := ssh.MarshalPrivateKey(priv, "test")
	if err != nil {
		t.Fatal(err)
	}
	enc, err := ssh.MarshalPrivateKeyWithPassphrase(priv, "test", []byte("pp"))
	if err != nil {
		t.Fatal(err)
	}
	sshPub, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	return testKeys{
		plainPEM:       string(pem.EncodeToMemory(plain)),
		encryptedPEM:   string(pem.EncodeToMemory(enc)),
		pub:            sshPub,
		authorizedLine: string(ssh.MarshalAuthorizedKey(sshPub)),
	}
}

func TestAuthMethods(t *testing.T) {
	k := newTestKeys(t)
	tests := []struct {
		name  string
		o     Options
		count int
	}{
		{"none", Options{}, 0},
		{"password only", Options{Password: "pw"}, 1},
		{"key only", Options{PrivateKey: k.plainPEM}, 1},
		{"key then password", Options{PrivateKey: k.plainPEM, Password: "pw"}, 2},
		{"encrypted key with passphrase", Options{PrivateKey: k.encryptedPEM, Passphrase: "pp"}, 1}, // scenario: Encrypted key with passphrase
		{"passphrase on a plain key is ignored", Options{PrivateKey: k.plainPEM, Passphrase: "pp"}, 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := authMethods(tc.o)
			if err != nil {
				t.Fatalf("authMethods(%v): %v", tc.o, err)
			}
			if len(got) != tc.count {
				t.Errorf("authMethods(%v) returned %d methods, want %d", tc.o, len(got), tc.count)
			}
		})
	}
}

func TestAuthMethodsErrors(t *testing.T) {
	k := newTestKeys(t)
	tests := []struct {
		name string
		o    Options
		want string
	}{
		{"encrypted key without passphrase", Options{PrivateKey: k.encryptedPEM},
			"sshConnection.privateKey: the key is encrypted; set sshConnection.passphrase"},
		{"wrong passphrase", Options{PrivateKey: k.encryptedPEM, Passphrase: "nope"},
			"sshConnection.passphrase: cannot decrypt sshConnection.privateKey"},
		{"garbage key", Options{PrivateKey: "KEYDATA-garbage", Password: "pw-123"},
			"sshConnection.privateKey: cannot parse the private key"},
		{"garbage key with passphrase", Options{PrivateKey: "KEYDATA-garbage", Passphrase: "pp-789"},
			"sshConnection.privateKey: cannot parse the private key"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) { // scenario: Errors and logs during failures
			_, err := authMethods(tc.o)
			if err == nil {
				t.Fatalf("authMethods(%v) = nil error, want %q", tc.o, tc.want)
			}
			if err.Error() != tc.want {
				t.Errorf("authMethods(%v) error = %q, want %q", tc.o, err, tc.want)
			}
			for _, secret := range []string{"KEYDATA", "pw-123", "pp-789", "nope"} {
				if strings.Contains(err.Error(), secret) {
					t.Errorf("authMethods error %q contains %q", err, secret)
				}
			}
		})
	}
}
