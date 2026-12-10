# 0015. Tarn identity, legacy identifiers and the compatibility promise

Status: proposed (2026-12-10) — set to accepted once reviewed

## Context

The port is its own project, Tarn (`github.com/Supporterino/tarn`), not part of the
democratic-csi organisation. Its first job is still to be a drop-in replacement for
democratic-csi 1.9.5: existing Helm releases must keep working when only the image changes
(ADR 0001). Some names are user-facing branding; others are written to storage systems and
Kubernetes objects and read back later.

## Decision

**Everything a person sees is Tarn.** Repository and Go module `github.com/Supporterino/tarn`,
binary `tarn`, image `ghcr.io/supporterino/tarn`, product name in logs (`product=tarn`) and in
`GetPluginInfo.manifest`, docs and brand per `brand/BRAND.md`.

**Everything stored or read keeps its upstream name**, permanently: `democratic-csi:*` ZFS user
properties, the `democratic-csi.org/` StorageClass parameter prefix, the 34 driver names,
restic/kopia tags, volume and snapshot id formats, `volume_context` keys, and the
`DEMOCRATIC_CSI_*` environment variables.

**Environment variables:** every upstream `DEMOCRATIC_CSI_<X>` is also read as `TARN_<X>`;
precedence is flag > `TARN_<X>` > `DEMOCRATIC_CSI_<X>`. Settings that are new in Tarn exist only
as `TARN_*` (for example `TARN_LOG_FORMAT`, `TARN_INTEGRATION`).

**Binary names:** one `tarn` binary with subcommands (`tarn liveness-probe`,
`tarn k8s-csi-cleaner`) that also dispatches on `argv[0]`, so the image can install
`bin/democratic-csi`, `bin/liveness-probe` and `bin/k8s-csi-cleaner` as symlinks to it.
`ENTRYPOINT ["bin/democratic-csi"]` stays as upstream.

**Compatibility promise and versioning:**

1. `0.x` up to `1.0.0` is the parity phase. Every release is a drop-in for democratic-csi
   1.9.5 for the drivers it implements; `1.0.0` is cut when the roadmap is done.
2. After `1.0.0`, new features are additive and opt-in (new config keys, new `TARN_*` settings,
   new driver names). An existing democratic-csi config keeps its exact behaviour.
3. Anything that would change the behaviour of an existing config, or stop the image being a
   drop-in, needs an ADR, a major version, and a migration note in `docs/migration.md`.

Versions carry no `v` prefix; how they are chosen and released is ADR 0017.

## Consequences

- `docs/compatibility.md` stays the contract; this ADR adds the naming rules on top.
- Users can move from `democraticcsi/democratic-csi` to `ghcr.io/supporterino/tarn` and back by
  changing the image only.
- The README and docs credit democratic-csi, and `LICENSE` keeps its copyright notice (MIT).
