package sshexec

import (
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"fmt"
	"net"
	"slices"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

// hostKeyCallback builds the host key check for o: any key when neither HostKey nor
// KnownHostsFile is set (upstream's behaviour), the fixed key, or the known_hosts file.
//
// Ported from src/utils/zfs_ssh_exec_client.js SshClient connect (no hostVerifier);
// hostKey and knownHostsFile are Tarn-only (ADR 0018).
func hostKeyCallback(o Options) (ssh.HostKeyCallback, error) {
	var inner ssh.HostKeyCallback
	switch {
	case o.HostKey != "" && o.KnownHostsFile != "":
		return nil, errors.New("sshConnection.hostKey and sshConnection.knownHostsFile are mutually exclusive; set only one")
	case o.HostKey != "":
		pub, _, _, _, err := ssh.ParseAuthorizedKey([]byte(o.HostKey))
		if err != nil {
			return nil, errors.New("sshConnection.hostKey: not a valid authorized_keys line")
		}
		inner = ssh.FixedHostKey(pub)
	case o.KnownHostsFile != "":
		cb, err := knownhosts.New(o.KnownHostsFile)
		if err != nil {
			return nil, fmt.Errorf("sshConnection.knownHostsFile: cannot read or parse %s: %w", o.KnownHostsFile, err)
		}
		inner = cb
	default:
		//nolint:gosec // G106: accepting any host key is upstream's default (ssh2 without hostVerifier), ADR 0018
		return ssh.InsecureIgnoreHostKey(), nil
	}
	return func(hostname string, remote net.Addr, key ssh.PublicKey) error {
		if err := inner(hostname, remote, key); err != nil {
			return fmt.Errorf("host key verification failed for %s: %w", hostname, err)
		}
		return nil
	}, nil
}

// hostKeyAlgorithms returns the host key algorithms to offer the server at addr, so it
// presents the key type the user pinned: x/crypto otherwise asks for its preferred type, and a
// server with several host keys then answers with a key the check cannot match. It returns nil
// (library default) when nothing is pinned or known_hosts has no entry for addr. cb must be
// the callback hostKeyCallback built for o.
func hostKeyAlgorithms(o Options, cb ssh.HostKeyCallback, addr string) []string {
	var types []string
	switch {
	case o.HostKey != "":
		pub, _, _, _, err := ssh.ParseAuthorizedKey([]byte(o.HostKey))
		if err != nil {
			return nil
		}
		types = []string{pub.Type()}
	case o.KnownHostsFile != "":
		// A key that cannot be listed makes the callback fail with the entries known for addr.
		probe, _, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return nil
		}
		pub, err := ssh.NewPublicKey(probe)
		if err != nil {
			return nil
		}
		var kerr *knownhosts.KeyError
		if !errors.As(cb(addr, &net.TCPAddr{}, pub), &kerr) {
			return nil
		}
		for _, k := range kerr.Want {
			types = append(types, k.Key.Type())
		}
	}
	var algs []string
	for _, t := range types {
		var add []string
		if t == ssh.KeyAlgoRSA {
			add = []string{ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256, ssh.KeyAlgoRSA}
		} else {
			add = []string{t}
		}
		for _, a := range add {
			if !slices.Contains(algs, a) {
				algs = append(algs, a)
			}
		}
	}
	return algs
}
