// Package volumeid derives and validates CSI volume ids from a CreateVolume name, including
// idTemplate rendering and the md5/crc8/crc16/crc32 hash strategies.
//
// Ported from democratic-csi (reference/democratic-csi):
//   - src/driver/index.js (getVolumeIdFromCall)
//   - src/utils/general.js (md5, crc8, crc16, crc32)
//
// Status: not yet implemented; see docs/roadmap.md for the request that fills it in.
package volumeid
