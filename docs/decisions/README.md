# Architecture decisions

Numbered ADRs in Context / Decision / Consequences form. A new decision takes the next free
number and adds a row here in the same change.

| ADR | Decision |
| --- | --- |
| [0001](0001-drop-in-compatibility.md) | Drop-in compatibility with upstream |
| [0002](0002-go-toolchain.md) | Go 1.27 and the toolchain directive |
| [0003](0003-dependency-allow-list.md) | A dependency allow-list instead of ad-hoc additions |
| [0004](0004-csi-spec-v1-only.md) | Serve csi.v1 from spec v1.14.0; --csi-version gates capabilities |
| [0005](0005-driver-composition.md) | Drivers by composition, not inheritance |
| [0006](0006-commands-without-a-shell.md) | Run tools as argv, never through a shell |
| [0007](0007-config-loading.md) | Config loading reproduces upstream's quirks |
| [0008](0008-handlebars.md) | Handlebars via a vendored, patched raymond |
| [0009](0009-truenas-websocket-jsonrpc.md) | TrueNAS over websocket JSON-RPC only |
| [0010](0010-logging.md) | log/slog with upstream level names and redaction |
| [0011](0011-platforms.md) | Linux in production, darwin for development, Windows for nodes |
| [0012](0012-testing.md) | Fakes, transcripts and golden files; no real tools in unit tests |
| [0013](0013-container-image.md) | A drop-in container image |
| [0014](0014-loomwright-workflow.md) | One request per change, upstream as an in-repo reference |
| [0015](0015-tarn-identity-and-legacy-identifiers.md) | Tarn identity, legacy identifiers and the compatibility promise |
| [0016](0016-multi-replica-controllers.md) | Multiple controller replicas: Lease-backed locks, stateless pagination |
| [0017](0017-releases-and-versions.md) | Releases: changie change files, a release PR, versions without "v" |
| [0018](0018-ssh-host-key-verification.md) | SSH host keys: accept any by default, opt-in verification under sshConnection |
| [0019](0019-structured-pipelines.md) | Structured two-stage pipelines (`zfs send \| zfs receive`) without a shell |
