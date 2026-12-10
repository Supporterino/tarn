# 0013. A drop-in container image

Status: proposed (2026-12-10) — set to accepted once reviewed

## Context

The democratic-csi Helm chart runs `bin/democratic-csi` from `/home/csi/app` and relies on host
wrappers (`iscsiadm`, `mount`, `zfs`, ...) installed in the image.

## Decision

Linux image `ghcr.io/supporterino/tarn`: multi-stage, `golang:1.27` builder, `debian:13-slim`
runtime with the same packages, wrappers and bundled tools as upstream's `Dockerfile`, the binary
at `/home/csi/app/bin/tarn` with `bin/democratic-csi`, `bin/liveness-probe` and
`bin/k8s-csi-cleaner` symlinks (ADR 0015), same `WORKDIR` and `ENTRYPOINT ["bin/democratic-csi"]`,
`linux/amd64` and `linux/arm64`. Windows: HostProcess image as
upstream's `Dockerfile.Windows`. Built by request 25.

## Consequences

- Users switch by changing the image tag.
- The image stays large (it carries node tooling); a slim controller-only image can follow later.
