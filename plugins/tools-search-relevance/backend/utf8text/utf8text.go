// Package utf8text cuts UTF-8 text to a size in bytes.
package utf8text

import "unicode/utf8"

// Truncate returns the longest prefix of text of at most limit bytes that ends at the start of a rune.
func Truncate(text string, limit int) string {
	if len(text) <= limit {
		return text
	}
	end := limit
	for end > 0 && !utf8.RuneStart(text[end]) {
		end--
	}
	return text[:end]
}
