<!-- ai-factory:questions:start -->
## Clarifications

### design: MergedOptions: is it acceptable that Tarn applies zfs.zvolBlocksize overlays to a copy, fixing upstream's leak of one StorageClass's zvolBlocksize into later CreateVolume calls, or must the leak be reproduced?

**Answer:** fix it

### design: Do the two deliberate deviations (non-mutating MergedOptions, deterministic parameter precedence) need an ADR, or are rows under Intentional differences in docs/compatibility.md enough?

**Answer:** rows are enough

<!-- ai-factory:questions:end -->
