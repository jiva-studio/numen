package identity

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// MaxDeviceNameLength is the most bytes of the name a device is listed under in the device chain.
const MaxDeviceNameLength = 64

// NormalizeDeviceName returns the name as the device chain lists it: valid UTF-8 with no control characters, trimmed,
// and cut at a character boundary to MaxDeviceNameLength bytes.
func NormalizeDeviceName(name string) string {
	name = strings.ToValidUTF8(name, "")
	name = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, name))
	if len(name) <= MaxDeviceNameLength {
		return name
	}
	cut := MaxDeviceNameLength
	for cut > 0 && !utf8.RuneStart(name[cut]) {
		cut--
	}
	return name[:cut]
}
