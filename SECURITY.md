# Security policy

Tarn runs with high privileges on Kubernetes nodes and holds credentials for storage systems, so
we take reports seriously.

## Reporting a vulnerability

Please **do not open a public issue**. Report privately through GitHub:
<https://github.com/Supporterino/tarn/security/advisories/new>

Include the affected version or commit, the driver and configuration involved (with secrets
removed), and steps to reproduce. You will get an acknowledgement within 7 days and a plan
within 30 days.

## Supported versions

Until `v1.0.0`, only the latest release receives fixes. After `v1.0.0`, the latest minor release
of the current major version does.

## Scope

In scope: the `tarn` binary, the container images published at `ghcr.io/supporterino/tarn`, and
the configuration it ships. Vulnerabilities in democratic-csi itself belong to
[its project](https://github.com/democratic-csi/democratic-csi); if one affects Tarn too, tell us.
