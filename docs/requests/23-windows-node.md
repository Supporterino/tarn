# Refined request

<!-- Tarn (Go port of democratic-csi), request 23: Windows nodes and vhd-ephemeral-inline. Run: loomwright run --request docs/requests/23-windows-node.md -->

## Original

Port Windows node support: the Node service on Windows HostProcess containers driving PowerShell
(`src/utils/windows.js`, `src/utils/powershell.js`) for SMB global mappings and iSCSI, with the
optional csi-proxy client (`src/utils/csi_proxy_client.js`), and the `vhd-ephemeral-inline` driver.
`GOOS=windows go build ./...` must succeed from this request on.

## Clarifications

- **scope**:
  - `internal/platform/windows`: a PowerShell runner on `command.Runner` (`-NoProfile -NonInteractive`, JSON output via `ConvertTo-Json`, upstream's `resultToArray`), and the cmdlet wrappers the node uses: items/junctions/symlinks, SMB global mapping and links, iSCSI target portals/targets/sessions/connections/disks, disk/partition/volume management (initialize, online, partition, format, resize), host storage cache update.
  - Windows node behaviour from `src/driver/index.js` (`NODE_OS_DRIVER_WINDOWS` paths): stage/unstage/publish/unpublish/stats/expand for `smb` and `iscsi` (and `hostpath` where upstream supports it), path normalisation, `CONTAINER_SANDBOX_MOUNT_POINT`.
  - csi-proxy client (filesystem, disk, volume, smb, system, iscsi API groups and versions from `node.csiProxy.services.*`) behind `node.csiProxy.enabled`; default off on HostProcess as upstream.
  - `vhd-ephemeral-inline`: NodePublish/Unpublish creating, mounting and removing a VHD(X) as upstream.
  - CI: add a `GOOS=windows` build job to `.github/workflows/ci.yml`.
- **out-of-scope**:
  - Windows controller mode (upstream does not support it).
- **verification**:
  - Unit tests for the PowerShell command builder and JSON parsing on every OS (fake runner, recorded outputs from Windows Server 2022/2025).
  - Node tests for smb and iscsi on fakes, built with `//go:build windows` where they need Windows types, others portable.
  - `GOOS=windows go vet ./...` and `GOOS=windows go build ./...` pass; `task check` passes on darwin.
- **constraints**:
  - Module allowed: `github.com/kubernetes-csi/csi-proxy/client`.
  - PowerShell scripts are passed as arguments to `powershell.exe -Command` built from fixed templates with values passed as parameters (`-ArgumentList`/env), never by string-concatenating user input.
- **extra**:
  - Upstream: `reference/democratic-csi/src/utils/windows.js`, `src/utils/powershell.js`, `src/utils/csi_proxy_client.js`, `src/driver/ephemeral-inline-vhd/index.js`, the Windows branches in `src/driver/index.js`, `Dockerfile.Windows`, `docker/entrypoint.ps1`, README section windows, `examples/vhd-ephemeral-inline*.yaml*`.
  - Depends on: 07, 08.

## Instructions for the architect

Treat the clarifications as part of the request. If they conflict with the original, the
clarification wins. Keep anything not named here out of scope. If a question only a human can
answer remains, list it in the handoff `openQuestions`; the factory asks it and records the
Q&A in `openspec/changes/<id>/questions.md`.

Project rules for this port:

- Read `AGENTS.md`, `ARCHITECTURE.md`, `docs/compatibility.md`, `docs/toolchain.md` and
  `docs/testing.md` before designing.
- Naming (ADR 0015): everything a user sees is Tarn (`tarn` binary, `TARN_*` env vars for new
  settings, `github.com/Supporterino/tarn` module); every identifier upstream stores or reads
  (ZFS properties, `democratic-csi.org/` parameters, `DEMOCRATIC_CSI_*` env vars, driver names)
  stays exactly as upstream has it.
- Read the upstream code cited under **extra** in `reference/democratic-csi/` before writing the
  spec. Every behaviour a user, Kubernetes or a storage system can observe becomes a requirement
  with at least one scenario, and the requirement names the upstream file and function it ports.
- Plan tests against `command.Fake`, replayed transcripts and golden files. Nothing in the unit
  suite may need root, Linux, a real tool or the network; it must pass on macOS.
- Split tasks by package and give every task `repo: "."`, `deps` and `touches`, so tasks in
  independent packages run in parallel and tasks in one package run in order.
- Only add modules from the allow-list in `docs/toolchain.md`.
- The last task adds one change file `.changes/unreleased/<Kind>-<YYYYMMDD>-<HHMMSS>.yaml`
  (kind `Added` for newly ported behaviour unless the request says otherwise, one user-facing
  sentence; format in `docs/releasing.md`) and updates this request's row in `docs/roadmap.md`
  (and `docs/driver-matrix.md` where a driver or building block changes status). Never edit
  `CHANGELOG.md`, create tags or set a version anywhere.
- Never edit anything under `reference/`.
