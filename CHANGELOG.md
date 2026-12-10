# Changelog

All notable changes to Tarn are listed here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project uses
[Semantic Versioning](https://semver.org/); see ADR 0015 for what the version numbers promise.

## Unreleased

### Added

- Project structure for the Go port of democratic-csi: package layout, Taskfile, linting and CI.
- Design documents: architecture, compatibility contract, driver matrix, toolchain, testing, ADRs
  0001–0016.
- 27 Loomwright requests that deliver the port (`docs/requests/`, `docs/roadmap.md`).
- Design for multiple controller replicas: Lease-backed operation locks and stateless page
  tokens (ADR 0016, request 27).
- Read-only snapshot of democratic-csi `next` @ `8797b2c` in `reference/`.
- Golden test vectors generated from upstream (config expansion, volume id hashing, Handlebars).
- Tarn brand: name, voice, logo and colours (`brand/`).
