<p align="center">
  <img src="brand/logo/tarn-logo.svg" alt="Tarn" height="64">
</p>

<p align="center"><strong>Every pool, one driver.</strong></p>

<p align="center">
  <a href="https://github.com/Supporterino/tarn/actions/workflows/ci.yml"><img src="https://github.com/Supporterino/tarn/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://pkg.go.dev/github.com/Supporterino/tarn"><img src="https://pkg.go.dev/badge/github.com/Supporterino/tarn.svg" alt="Go Reference"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-1F3A4D" alt="MIT license"></a>
</p>

Tarn is a Kubernetes CSI driver for ZFS-based and other storage: TrueNAS, ZFS over ssh, local
ZFS, Synology, NFS/SMB/Lustre shares, ObjectiveFS and inline ephemeral volumes, over NFS, SMB,
iSCSI and NVMe-oF. It is a Go port of [democratic-csi](https://github.com/democratic-csi/democratic-csi)
(`next` branch) and a drop-in replacement for it.

> **Status: walking skeleton.** The package layout, tooling and design documents are in place;
> the drivers are delivered request by request, see [docs/roadmap.md](docs/roadmap.md). Do not
> run it against real storage yet.

## Why

- **Drop-in.** Same flags, driver config YAML, driver names, volume ids and on-array metadata as
  democratic-csi 1.9.5, so an existing Helm release only changes its image
  (`democraticcsi/democratic-csi` → `ghcr.io/supporterino/tarn`). Contract:
  [docs/compatibility.md](docs/compatibility.md).
- **Current stack.** Go 1.27, CSI spec v1.14, grpc-go 1.85, client-go 0.37, `log/slog`; one static
  binary, no runtime proto loading ([docs/toolchain.md](docs/toolchain.md)).
- **Testable without hardware.** Every tool and API call goes through fakes in unit tests, and
  csi-sanity runs in-process ([docs/testing.md](docs/testing.md)).

Until `1.0.0` every release aims at parity with democratic-csi; after that, new features are
opt-in and never change how an existing config behaves (ADR 0015). Releases and versions (no
`v` prefix): [docs/releasing.md](docs/releasing.md).

## Documents

| Document | Contents |
| --- | --- |
| [ARCHITECTURE.md](ARCHITECTURE.md) | design and package responsibilities |
| [docs/compatibility.md](docs/compatibility.md) | the drop-in contract |
| [docs/driver-matrix.md](docs/driver-matrix.md) | every upstream driver → Go package → request |
| [docs/roadmap.md](docs/roadmap.md) | the 27 requests, order and status |
| [docs/loomwright.md](docs/loomwright.md) | developing with the [Loomwright](https://github.com/Supporterino/Loomwright) factory |
| [docs/toolchain.md](docs/toolchain.md) | versions and the dependency allow-list |
| [docs/releasing.md](docs/releasing.md) | change files, release PR, versions and image tags |
| [docs/testing.md](docs/testing.md) | test layers |
| [docs/decisions/](docs/decisions/) | architecture decisions |
| [brand/BRAND.md](brand/BRAND.md) | name, voice, logo, colours |
| [CONTRIBUTING.md](CONTRIBUTING.md) | how to contribute |

## Building

Needs Go 1.27 and [Task](https://taskfile.dev) (`brew install go go-task`); `task tools`
installs the pinned linter.

```bash
task check   # gofmt, go vet, golangci-lint, go test -race
task build   # bin/tarn
task         # list every task
```

## Credits

Tarn exists because of [democratic-csi](https://github.com/democratic-csi/democratic-csi) by
Travis Glenn Hansen and its contributors. Its behaviour is the specification Tarn is tested
against; a snapshot lives read-only in [reference/](reference/).

## License

MIT, like democratic-csi; see [LICENSE](LICENSE).
