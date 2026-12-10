# Toolchain and dependencies

Versions checked against the Go module proxy and go.dev on 2026-12-10. Update this file in the
same change that bumps a version.

## Toolchain

| Tool | Version | Notes |
| --- | --- | --- |
| Go | 1.27 (`go 1.27`, `toolchain go1.27.5` in `go.mod`) | Uses the 1.27 standard library: `uuid`, `encoding/json/v2`, `log/slog`, `testing/synctest`. Support policy: the two latest Go releases, as upstream Go does. |
| golangci-lint | v2.16.0 | Config in `.golangci.yml` (v2 format). Loomwright's lint gate is `golangci-lint run`. |
| Task | v3.55.0 | Task runner, `Taskfile.yml` (schema version 3). `task --list` shows every task. |
| govulncheck | v1.10.0 (`golang.org/x/vuln`) | `task vuln` |
| changie | v1.27.0 | Change files and `CHANGELOG.md` (ADR 0017); `task tools` installs it. |
| goreleaser | v2.20.5 | Added by request 25; builds from tags without a `v` prefix. |
| csi-sanity | `github.com/kubernetes-csi/csi-test/v5` v5.6.0, used as a library from tests | No separate binary. |

Install on macOS:

```bash
brew install go go-task           # check versions match the table
task tools                        # golangci-lint, govulncheck and changie at the pinned versions
```

The Loomwright Go gates run `gofmt -l .`, `golangci-lint run`, `go vet ./...` and
`go test -race ./...`, so all four must be on `PATH`.

## Approved dependencies

The Go standard in `.opencode/` tells agents not to add modules that `go.mod` does not already
require. For this port that would block every request, so **this table is the allow-list**:
a request may add any module listed here, at this version or newer, without asking. Anything
else needs a new ADR in the same change.

| Module | Version | Used for | First request |
| --- | --- | --- | --- |
| `github.com/spf13/cobra` | v1.10.2 | command line | 01 |
| `github.com/spf13/pflag` | v1.1.0 | flags (via cobra) | 01 |
| `go.yaml.in/yaml/v4` | v4.0.0 | driver config YAML (YAML 1.2). Fallback `go.yaml.in/yaml/v3` v3.0.6 if v4 decodes any corpus file differently from js-yaml | 01 |
| `github.com/container-storage-interface/spec` | v1.14.0 | CSI protobufs and gRPC stubs | 02 |
| `google.golang.org/grpc` | v1.85.1 | gRPC server and clients | 02 |
| `google.golang.org/protobuf` | v1.36.12 | protobuf runtime | 02 |
| `github.com/kubernetes-csi/csi-lib-utils` | v0.25.0 | `protosanitizer` for log redaction | 02 |
| `github.com/kubernetes-csi/csi-test/v5` | v5.6.0 | csi-sanity in tests | 02 |
| `golang.org/x/sync` | v0.25.0 | `errgroup`, `singleflight` | 02 |
| `github.com/Masterminds/semver/v3` | v3.5.0 | `--csi-version` and TrueNAS/DSM version constraints | 03 |
| `github.com/hashicorp/golang-lru/v2` | v2.0.7 | the shared LRU cache (upstream `lru-cache`, max 500) | 03 |
| `k8s.io/client-go`, `k8s.io/api`, `k8s.io/apimachinery` | v0.37.4 | PV/PVC lookup (`internal/kube`), `k8s-csi-cleaner` | 03 |
| `golang.org/x/crypto` | v0.61.0 | `ssh` | 04 |
| `golang.org/x/sys` | v0.51.0 | `unix`, `windows` syscalls | 06 |
| `k8s.io/mount-utils` | v0.37.4 | mount table, safe format and mount, resize helpers | 06 |
| `k8s.io/utils` | latest pseudo-version | only what `mount-utils` needs | 06 |
| `github.com/coder/websocket` | v1.8.16 | TrueNAS JSON-RPC over websocket | 15 |
| `github.com/kubernetes-csi/csi-proxy/client` | v1.3.0 | optional csi-proxy on Windows | 23 |
| `github.com/google/go-cmp` | v0.7.0 | test comparisons (`cmp.Diff`) | 01 |
| `go.uber.org/goleak` | v1.3.0 | goroutine leak checks in server and client tests | 02 |

Vendored, not imported: `github.com/mailgun/raymond/v2` v2.0.48 (MIT) is copied into
`internal/tmpl/raymond` with its escaping patched to Handlebars 4.7.8 (ADR 0008).

Standard library first: `log/slog` for logging (no zap/logrus/zerolog), `uuid` for UUIDs (no
`google/uuid`), `encoding/json/v2` for new JSON code, `hash/crc32` and `crypto/md5` for id
hashing, `os/exec` for commands, `net/http` for the DSM client. CRC-8 and CRC-16 are implemented
in `internal/volumeid` (they are a few lines each and must match npm `crc` 4.3.2 exactly).

Never add: an assertion library (`testify` etc.), a mocking framework, viper, a second logging
library, a second YAML library, `github.com/pkg/errors`.

## Upgrades

Dependabot (`.github/dependabot.yml`) opens weekly grouped PRs for Go modules, GitHub Actions and
base images. A bump that changes behaviour visible in `docs/compatibility.md` is a Loomwright
request, not a dependency PR.
