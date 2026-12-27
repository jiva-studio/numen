package session

// TruncateText returns the first limit characters of text, or text itself, byte for byte, when it has no more.
func TruncateText(text string, limit int) string {
	if runes := []rune(text); len(runes) > limit {
		return string(runes[:limit])
	}
	return text
}
