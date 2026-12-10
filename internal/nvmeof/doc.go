// Package nvmeof wraps nvme-cli for host identity, connect, disconnect and namespace device
// resolution with native or dm multipath.
//
// Ported from democratic-csi (reference/democratic-csi):
//   - src/utils/nvmeof.js
//   - bin/democratic-csi (/etc/nvme hostid/hostnqn)
//
// Status: not yet implemented; see docs/roadmap.md for the request that fills it in.
package nvmeof
