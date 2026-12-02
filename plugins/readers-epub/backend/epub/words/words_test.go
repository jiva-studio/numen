package words_test

import (
	"testing"

	"github.com/jiva-studio/numen/plugins/readers-epub/backend/epub/words"
)

func TestHasTokenBytesWhitespaceOnly(t *testing.T) {
	if words.HasTokenBytes([]byte("   "), "pagebreak") {
		t.Errorf("HasTokenBytes on whitespace-only bytes returned true, want false")
	}
}

func TestHasTokenBytesSingleCharacter(t *testing.T) {
	if !words.HasTokenBytes([]byte("a"), "a") {
		t.Errorf("HasTokenBytes on single character returned false, want true")
	}
	for _, sep := range []string{" ", "\t", "\n", "\r"} {
		input := []byte("first" + sep + "second" + sep + "third")
		if !words.HasTokenBytes(input, "second") {
			t.Errorf("HasTokenBytes(%q, \"second\") = false, want true", input)
		}
		if words.HasTokenBytes(input, "missing") {
			t.Errorf("HasTokenBytes(%q, \"missing\") = true, want false", input)
		}
	}
}

func TestNormalizeSpaces(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"   \t\n  ", ""},
		{"hello   world\t\nagain", "hello world again"},
	}
	for _, tc := range cases {
		if got := words.NormalizeSpaces(tc.in); got != tc.want {
			t.Errorf("NormalizeSpaces(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestHasToken(t *testing.T) {
	if !words.HasToken("nav  TOC  other", "toc") {
		t.Errorf("HasToken expected true for case-insensitive match")
	}
	if words.HasToken("nav other", "toc") {
		t.Errorf("HasToken expected false when token absent")
	}
	if words.HasToken("   ", "toc") {
		t.Errorf("HasToken expected false on whitespace-only input")
	}
}
