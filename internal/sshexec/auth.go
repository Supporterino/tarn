package sshexec

import (
	"crypto/x509"
	"errors"

	"golang.org/x/crypto/ssh"
)

// authMethods builds the ssh auth methods for o, public key first, then password, as ssh2 does.
// Parse errors have fixed text: parser output can echo key material, so it is never wrapped.
//
// Ported from src/utils/zfs_ssh_exec_client.js SshClient connect.
func authMethods(o Options) ([]ssh.AuthMethod, error) {
	var methods []ssh.AuthMethod
	if o.PrivateKey != "" {
		signer, err := parseSigner(o.PrivateKey, o.Passphrase)
		if err != nil {
			return nil, err
		}
		methods = append(methods, ssh.PublicKeys(signer))
	}
	if o.Password != "" {
		methods = append(methods, ssh.Password(o.Password))
	}
	return methods, nil
}

func parseSigner(key, passphrase string) (ssh.Signer, error) {
	errParse := errors.New("sshConnection.privateKey: cannot parse the private key")
	pem := []byte(key)
	var missing *ssh.PassphraseMissingError

	if passphrase == "" {
		signer, err := ssh.ParsePrivateKey(pem)
		if errors.As(err, &missing) {
			return nil, errors.New("sshConnection.privateKey: the key is encrypted; set sshConnection.passphrase")
		}
		if err != nil {
			return nil, errParse
		}
		return signer, nil
	}

	signer, err := ssh.ParsePrivateKeyWithPassphrase(pem, []byte(passphrase))
	if err == nil {
		return signer, nil
	}
	errDecrypt := errors.New("sshConnection.passphrase: cannot decrypt sshConnection.privateKey")
	if errors.Is(err, x509.IncorrectPasswordError) {
		return nil, errDecrypt
	}
	// A passphrase on a key that is not encrypted is ignored, as ssh2 does.
	signer, plainErr := ssh.ParsePrivateKey(pem)
	if errors.As(plainErr, &missing) {
		return nil, errDecrypt
	}
	if plainErr != nil {
		return nil, errParse
	}
	return signer, nil
}
