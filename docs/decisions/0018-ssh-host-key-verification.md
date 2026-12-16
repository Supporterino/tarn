# 0018. SSH host keys: accept any by default, opt-in verification under sshConnection

Status: proposed (2026-12-16) — set to accepted once reviewed

## Context

Upstream configures ssh2 without a `hostVerifier`, so the client accepts whatever host key the
server presents. That is open to a man-in-the-middle on the path to the storage host. Request 04
asks for opt-in verification.

`docs/compatibility.md` §2 says new Tarn-only settings live under the top-level `tarn` key. These
two keys describe one ssh connection, and the request names them under `sshConnection`. Upstream
passes the whole `sshConnection` object to ssh2, which ignores unknown keys, so a config that
carries them stays usable with the upstream image.

## Decision

- **Default: accept any host key**, as upstream does (ADR 0001, ADR 0015). Existing deployments
  keep working without changes.
- `sshConnection.hostKey`: one public key in `authorized_keys` format (`ssh-ed25519 AAAA…`). Only
  that key is accepted (`ssh.FixedHostKey` from `golang.org/x/crypto/ssh`).
- `sshConnection.knownHostsFile`: path to an OpenSSH `known_hosts` file with an entry for
  `[host]:port`, or `host` on port 22 (`golang.org/x/crypto/ssh/knownhosts`).
- Setting both is a start-up error that names both keys.
- A rejected key fails the command with `host key verification failed`.
- These two keys are the exception to the "under `tarn`" rule in §2, recorded here.
- `sshConnection.passphrase` (which ssh2 receives with the rest of the object upstream) is
  honoured for encrypted private keys.

## Consequences

- Verification is off unless an operator configures it. Operators mount the `known_hosts` file
  into the pod or inline the key in the config.
- Error messages and logs never contain secrets (passwords, private keys, passphrases).
- The user documentation (request 26) lists both keys, generated from the `Options` doc comments
  in `internal/sshexec`.
