# Tarn brand

**Tarn** — *Every pool, one driver.*

A tarn is a small mountain lake held in a basin a glacier carved out: still, deep, and fed from
many slopes. Tarn the project is a Kubernetes CSI driver that serves volumes from many kinds of
storage pools (ZFS, TrueNAS, Synology, NFS, SMB, iSCSI, NVMe-oF) through one driver. It is a Go
port of [democratic-csi](https://github.com/democratic-csi/democratic-csi) and a drop-in
replacement for it.

## Name

- Written **Tarn** in prose, `tarn` in code, commands, images and URLs. Never TARN (except the
  `TARN_*` environment variable prefix), never "Tarn CSI" as a product name; "the Tarn CSI
  driver" is fine in a sentence.
- First mention in a document: "Tarn, a drop-in replacement for democratic-csi". Afterwards just
  "Tarn". Always credit democratic-csi when the context is migration or compatibility.

## Voice

Calm, precise, from one operator to another.

- Say what it does and what it guarantees; leave out adjectives that promise ("blazing", "magic",
  "seamless").
- Prefer the concrete: "keeps every ZFS property democratic-csi wrote" over "fully compatible".
- Admit limits plainly, in the same place as the feature ("SMB on Synology is not supported,
  as in democratic-csi").
- Short sentences. British or American spelling, but one per document.

## Mark

The mark is a ridge over a pool: two peaks (the cirque that holds the water) above a basin with
two depth lines (datasets and snapshots under the surface).

| File | Use |
| --- | --- |
| `logo/tarn-mark.svg` | the mark on light backgrounds |
| `logo/tarn-mark-on-dark.svg` | the mark on Deep Tarn or other dark backgrounds |
| `logo/tarn-logo.svg` | mark + wordmark, horizontal, for README headers and docs |
| `logo/tarn-icon.svg`, `logo/tarn-icon-512.png` | square app/org avatar (rounded Deep Tarn tile) |
| `logo/social-preview.svg`, `logo/social-preview.png` | 1280×640 GitHub social preview |

Rules: keep clear space of at least the height of the lower depth line around the mark; do not
rotate, outline, add effects or recolour outside the palette; minimum size 16 px for the mark,
24 px height for the logo. The wordmark is Inter SemiBold, lower case, tracking −0.5; the SVG
uses live text, so render or outline it with Inter installed when exporting bitmaps.

## Colour

| Name | Hex | Use |
| --- | --- | --- |
| Deep Tarn | `#1F3A4D` | primary: mark, headings, dark backgrounds |
| Glacier | `#CFE3EA` | light backgrounds, mark on dark |
| Slate | `#4A5560` | body text, secondary UI |
| Moss | `#6FA37A` | healthy / ready / success states, accents |
| Signal | `#D9822B` | warnings only (degraded, deprecated) |

Contrast: Deep Tarn on Glacier 8.9:1 and Slate on Glacier 5.7:1 pass WCAG AA for body text.
Moss on Deep Tarn is 4.1:1, so use it only for large text (≥ 24 px), icons and accents, never for
body text.

## Type

- **Inter** for text and headings (SemiBold 600 for headings, Regular 400 for body).
- **JetBrains Mono** for code, config and command lines.

## Naming system

| Thing | Name |
| --- | --- |
| Repository | `github.com/Supporterino/tarn` |
| Go module | `github.com/Supporterino/tarn` |
| Binary | `tarn` (the image also installs `democratic-csi`, `liveness-probe`, `k8s-csi-cleaner` as compatibility names) |
| Container image | `ghcr.io/supporterino/tarn` |
| New environment variables | `TARN_*` (legacy `DEMOCRATIC_CSI_*` are still read, see `docs/compatibility.md`) |
| Suggested CSI driver names in new docs | `<protocol>.tarn.<your-domain>`, e.g. `nfs.tarn.example.com` (existing installations keep theirs) |
| Versions and tags | `MAJOR.MINOR.PATCH` without a `v` (`0.1.0`, not `v0.1.0`), starting at `0.1.0`; `1.0.0` marks parity with democratic-csi 1.9.5 (ADR 0017) |

## What keeps the democratic-csi name

Identifiers that live on storage systems or in existing Kubernetes objects keep their upstream
spelling forever, because renaming them would orphan existing volumes: the `democratic-csi:*` ZFS
user properties, the `democratic-csi.org/` StorageClass parameter prefix, the `DEMOCRATIC_CSI_*`
environment variables, restic/kopia tags (`source=democratic-csi`), and the 34 driver names
(`freenas-api-nfs`, `zfs-generic-iscsi`, …). See ADR 0015.
