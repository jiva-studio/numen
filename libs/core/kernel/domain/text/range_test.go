package text_test

import (
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/text"
)

func TestTrimToWholeCharacters(t *testing.T) {
	for _, c := range []struct {
		name  string
		start int
		raw   string
		whole int
		from  int
		want  string
	}{
		{"whole characters stay", 2, "śā", 10, 2, "śā"},
		{"a range opened inside a character", 1, "\x9bā", 10, 2, "ā"},
		{"a range closed inside a character", 0, "ś\xc4", 10, 0, "ś"},
		{"one byte of a character is left off", 0, "\xe2", 10, 0, ""},
		{"two bytes of a character are left off", 0, "\xe2\x82", 10, 0, ""},
		{"three bytes of a character are left off", 0, "\xf0\x9f\xaa", 10, 0, ""},
		{"only the inside of a character", 1, "\x80", 5, 2, ""},
		{"the file begins inside a character", 0, "\x80abc", 10, 0, "\x80abc"},
		{"the file ends inside a character", 0, "a\xe2\x82", 3, 0, "a\xe2\x82"},
		{"a character cut short before the last one", 0, "\xc5a", 10, 0, "\xc5a"},
		{"a character cut short before the one left off", 0, "\xc5\xc5", 10, 0, "\xc5"},
		{"nothing", 4, "", 10, 4, ""},
	} {
		from, got := text.TrimToWholeCharacters(c.start, []byte(c.raw), c.whole)
		if from != c.from || string(got) != c.want {
			t.Errorf("%s: %q from %d, want %q from %d", c.name, got, from, c.want, c.from)
		}
	}
}
