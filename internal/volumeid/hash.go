package volumeid

import (
	"crypto/md5" //nolint:gosec // md5 is an id hash strategy upstream offers, not a security measure
	"encoding/hex"
	"hash/crc32"
	"strconv"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Hash applies the named hash strategy (md5, crc8, crc16 or crc32, case-insensitive) to s.
// md5 returns lowercase hex and the crc strategies return the checksum as a decimal string.
// An unknown strategy returns a status error with code InvalidArgument.
//
// Ported from src/driver/index.js getVolumeIdFromCall and src/utils/general.js md5/crc8/crc16/crc32.
func Hash(strategy, s string) (string, error) {
	switch strings.ToLower(strategy) {
	case "md5":
		sum := md5.Sum([]byte(s)) //nolint:gosec // see import
		return hex.EncodeToString(sum[:]), nil
	case "crc8":
		return strconv.FormatUint(uint64(crc8(s)), 10), nil
	case "crc16":
		return strconv.FormatUint(uint64(crc16(s)), 10), nil
	case "crc32":
		return strconv.FormatUint(uint64(crc32.ChecksumIEEE([]byte(s))), 10), nil
	}
	return "", status.Error(codes.InvalidArgument, "unkown hash strategy: "+strategy) //nolint:misspell // upstream message (docs/compatibility.md §4)
}

// crc8 is CRC-8 (poly 0x07, init 0, no reflection, no xorout) as npm crc 4.3.2 crc8.
func crc8(s string) uint8 {
	var crc uint8
	for i := 0; i < len(s); i++ {
		crc ^= s[i]
		for range 8 {
			if crc&0x80 != 0 {
				crc = crc<<1 ^ 0x07
			} else {
				crc <<= 1
			}
		}
	}
	return crc
}

// crc16 is CRC-16/ARC (reflected poly 0xA001, init 0) as npm crc 4.3.2 crc16.
func crc16(s string) uint16 {
	var crc uint16
	for i := 0; i < len(s); i++ {
		crc ^= uint16(s[i])
		for range 8 {
			if crc&1 != 0 {
				crc = crc>>1 ^ 0xA001
			} else {
				crc >>= 1
			}
		}
	}
	return crc
}
