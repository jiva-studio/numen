// Package healthkey builds the keys of the health items of the plugin and truncates their texts to the lengths the host takes.
package healthkey

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"unicode/utf8"
)

// MaxLength is the longest key the host takes.
const MaxLength = 32

const tokenLength = 8

// MaxPrefixLength is the longest prefix Create takes: the prefix, a hyphen and the token fill MaxLength.
const MaxPrefixLength = MaxLength - 1 - tokenLength

// Create returns the key of the item that prefix names for the vault or request id: the prefix, a hyphen and
// eight hex digits of the SHA-256 of id, so ids of any length give distinct short keys.
func Create(prefix, id string) string {
	return prefix + "-" + getToken(id)
}

// IsOf reports whether Create gave the key for id, with any prefix.
func IsOf(key, id string) bool {
	return strings.HasSuffix(key, "-"+getToken(id))
}

func getToken(id string) string {
	sum := sha256.Sum256([]byte(id))
	return hex.EncodeToString(sum[:])[:tokenLength]
}

// TruncateText returns the first limit characters of text, or text itself, byte for byte, when it has no more.
func TruncateText(text string, limit int) string {
	if runes := []rune(text); len(runes) > limit {
		return string(runes[:limit])
	}
	return text
}

// ShortenName returns name, or its first characters and an ellipsis when it has more than limit characters, limit in all.
func ShortenName(name string, limit int) string {
	if utf8.RuneCountInString(name) <= limit {
		return name
	}
	return TruncateText(name, max(limit-1, 0)) + "…"
}
