package sshexec

import (
	"errors"
	"fmt"
	"net"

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
