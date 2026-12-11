package volumeid

import (
	"strings"
	"unicode/utf16"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Validate reports whether id is a usable volume id: 1 to 128 UTF-16 units, only
// [A-Za-z0-9_-], beginning with an alphanumeric character. Failures are status errors with
// code InvalidArgument and upstream's messages.
//
// Ported from src/driver/index.js getVolumeIdFromCall.
func Validate(id string) error {
	units := 0
	for _, r := range id {
		units += utf16.RuneLen(r)
	}
	if units > 128 {
		return status.Errorf(codes.InvalidArgument, "generated volume_id '%s' is too large", id)
	}
	if units < 1 {
		return status.Errorf(codes.InvalidArgument, "generated volume_id '%s' is too small", id)
	}

	var invalid strings.Builder
	seen := map[rune]bool{}
	for _, r := range id {
		if !isAlnum(r) && r != '_' && r != '-' && !seen[r] {
			seen[r] = true
			invalid.WriteRune(r)
		}
	}
	if invalid.Len() > 0 {
		return status.Errorf(codes.InvalidArgument, "generated volume_id '%s' contains invalid characters: '%s'", id, invalid.String())
	}
	if !isAlnum(rune(id[0])) {
		return status.Errorf(codes.InvalidArgument, "generated volume_id '%s' must begin with alphanumeric character", id)
	}
	return nil
}

func isAlnum(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9'
}
