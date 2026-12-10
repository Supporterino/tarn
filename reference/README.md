# Upstream reference (read-only)

`democratic-csi/` is a snapshot of the Node.js implementation this repository ports to Go.

| | |
| --- | --- |
| Repository | https://github.com/democratic-csi/democratic-csi |
| Branch | `next` |
| Commit | `8797b2cd88ac790f1d719f19b204d65200d90820` (2026-10-03) |
| Upstream version | 1.9.5 (`package.json` says 1.9.0; `CHANGELOG.md` is authoritative) |
| License | MIT, see `democratic-csi/LICENSE` |

It is here so the Loomwright explorers, the architect and the implementers can read the
behaviour they are porting without network access, and so the Graphify graph links Go
packages to the JavaScript they replace.

## Rules

- Never edit anything under `reference/`. It is evidence, not code.
- Never import, build or execute it. It contains no Go code and no `package.json`.
- Cite it by path in specs and reviews, for example
  `reference/democratic-csi/src/driver/controller-zfs/index.js` (`CreateVolume`).
- `examples/` and `ci/configs/` are the compatibility corpus: every one of those driver
  configs must load in the Go port (see `docs/compatibility.md`).

## What was changed in the snapshot

Only file names, so that Loomwright's language detection does not treat the snapshot as a
TypeScript or Helm project:

- `package.json` → `package.json.txt`
- `.github/workflows/main.yml` → `.github/workflows/main.yml.txt` (`.github/bin/` is copied as is)
- Plain Kubernetes manifests in `examples/` got a `.txt` suffix:
  `node-manual-{iscsi,nfs,nvmeof,objectivefs,smb}-pv.yaml`,
  `containerd-oci-ephemeral-inline-pod.yaml`,
  `containerd-oci-ephemeral-inline-pod-windows.yaml`,
  `vhd-ephemeral-inline-pod-windows.yaml`.

Left out on purpose: `node_modules`, `package-lock.json`, the `csi_proto/` and
`csi_proxy_proto/` copies (the port uses the Go modules instead), `.devcontainer`,
`Vagrantfile` and `hack/`.

## Refreshing

When upstream `next` moves, replace the directory with a new snapshot, apply the same renames,
update the commit above, and file a Loomwright request that lists what changed in
`src/` since the previous commit.

Delete `reference/` once the port has reached parity and the roadmap is closed.
