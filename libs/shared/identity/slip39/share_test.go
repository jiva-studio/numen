package slip39_test

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/identity/slip39"
)

func differentWord(tb testing.TB, list []string, word string) string {
	tb.Helper()
	for _, candidate := range list {
		if candidate != word {
			return candidate
		}
	}
	tb.Fatal("the word list has one word")
	return ""
}

func checkMnemonic(t *testing.T, mnemonic []string) {
	t.Helper()

	t.Run("ReadsAMnemonicOf33Words", func(t *testing.T) {
		t.Parallel()
		words := slices.Clone(mnemonic)
		if len(words) != 33 {
			t.Fatalf("the vector has %d words, want 33", len(words))
		}
		share, err := slip39.ParseShare(words)
		if err != nil {
			t.Fatal(err)
		}
		if len(share.Value) != 32 {
			t.Errorf("value has %d bytes, want 32", len(share.Value))
		}
		if got := share.Words(); strings.Join(got, " ") != strings.Join(words, " ") {
			t.Errorf("Words() = %v, want %v", got, words)
		}
	})

	t.Run("TrimsAndLowerCasesEachWord", func(t *testing.T) {
		t.Parallel()
		words := slices.Clone(mnemonic)
		noisy := make([]string, len(words))
		for i, word := range words {
			noisy[i] = "  " + strings.ToUpper(word) + "\t"
		}
		got, err := slip39.ParseShare(noisy)
		if err != nil {
			t.Fatal(err)
		}
		want, err := slip39.ParseShare(words)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got.Value, want.Value) || got.Identifier != want.Identifier {
			t.Error("the noisy words parse to another share")
		}
	})

	t.Run("RefusesAWrongWordCount", func(t *testing.T) {
		t.Parallel()
		words := slices.Clone(mnemonic)
		for _, count := range []int{0, 1, 19, 32} {
			if _, err := slip39.ParseShare(words[:count]); !errors.Is(err, slip39.ErrWordCount) {
				t.Errorf("%d words: error = %v, want ErrWordCount", count, err)
			}
		}
		if _, err := slip39.ParseShare(append(slices.Clone(words), "academic")); !errors.Is(err, slip39.ErrWordCount) {
			t.Error("34 words are accepted")
		}
	})

	t.Run("RefusesAnUnknownWordAndNamesItsPosition", func(t *testing.T) {
		t.Parallel()
		words := slices.Clone(mnemonic)
		words[6] = "notaword"
		_, err := slip39.ParseShare(words)
		if !errors.Is(err, slip39.ErrUnknownWord) {
			t.Fatalf("error = %v, want ErrUnknownWord", err)
		}
		if !strings.Contains(err.Error(), "7") {
			t.Errorf("error %q does not name the position 7", err)
		}
		if strings.Contains(err.Error(), "notaword") {
			t.Errorf("error %q echoes the word", err)
		}
	})

	t.Run("RefusesAWordOfTheBIP39ListThatIsNotInTheSLIP39List", func(t *testing.T) {
		t.Parallel()
		words := slices.Clone(mnemonic)
		words[0] = "abandon"
		if _, err := slip39.ParseShare(words); !errors.Is(err, slip39.ErrUnknownWord) {
			t.Errorf("error = %v, want ErrUnknownWord", err)
		}
	})

	t.Run("RefusesOneChangedWordByChecksum", func(t *testing.T) {
		t.Parallel()
		list := readWordList(t)
		for at := range 33 {
			words := slices.Clone(mnemonic)
			words[at] = differentWord(t, list, words[at])
			if _, err := slip39.ParseShare(words); !errors.Is(err, slip39.ErrChecksum) {
				t.Errorf("word %d changed: error = %v, want ErrChecksum", at+1, err)
			}
		}
	})

	t.Run("RefusesTwoSwappedWords", func(t *testing.T) {
		t.Parallel()
		words := slices.Clone(mnemonic)
		words[3], words[9] = words[9], words[3]
		if _, err := slip39.ParseShare(words); !errors.Is(err, slip39.ErrChecksum) {
			t.Errorf("error = %v, want ErrChecksum", err)
		}
	})

	t.Run("PrintsAPlaceholderInsteadOfTheValue", func(t *testing.T) {
		t.Parallel()
		share, err := slip39.ParseShare(slices.Clone(mnemonic))
		if err != nil {
			t.Fatal(err)
		}
		plain := fmt.Sprintf("%v", share)
		if plain != "[slip39 share]" {
			t.Errorf("%%v = %q, want [slip39 share]", plain)
		}
		detailed := fmt.Sprintf("%#v", share)
		if detailed != "[slip39 share]" {
			t.Errorf("%%#v = %q, want [slip39 share]", detailed)
		}
		words := share.Words()
		value := fmt.Sprint(share.Value)
		for _, text := range []string{fmt.Sprintf("%+v", share), detailed, fmt.Sprint(share)} {
			for _, word := range words {
				if strings.Contains(text, " "+word+" ") {
					t.Errorf("%q prints the word %q", text, word)
				}
			}
			if strings.Contains(text, value) {
				t.Errorf("%q prints the value", text)
			}
		}
	})
}

func TestParseShare_RoundTripsBoundarySecretLengths(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		size      int
		wordCount int
	}{
		{"20-byte secret with zero padding", 20, 23},
		{"24-byte secret with 8-bit padding", 24, 27},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			value := make([]byte, tt.size)
			for i := range value {
				value[i] = byte(i*11 + 3)
			}
			share := slip39.Share{
				Identifier:        0x1234,
				Extendable:        true,
				IterationExponent: 1,
				GroupThreshold:    1,
				GroupCount:        1,
				MemberThreshold:   1,
				Value:             value,
			}
			words := share.Words()
			if len(words) != tt.wordCount {
				t.Fatalf("Words() gave %d words, want %d", len(words), tt.wordCount)
			}
			parsed, err := slip39.ParseShare(words)
			if err != nil {
				t.Fatalf("ParseShare(%d words) error = %v", len(words), err)
			}
			if !bytes.Equal(parsed.Value, value) {
				t.Errorf("parsed Value = %x, want %x", parsed.Value, value)
			}
		})
	}
}

func TestParseShare_RefusesGroupThresholdAboveGroupCount(t *testing.T) {
	t.Parallel()
	share := slip39.Share{
		Identifier:        0x1234,
		Extendable:        true,
		IterationExponent: 1,
		GroupThreshold:    3,
		GroupCount:        2,
		MemberThreshold:   1,
		Value:             make([]byte, 16),
	}
	if _, err := slip39.ParseShare(share.Words()); !errors.Is(err, slip39.ErrInvalidShare) {
		t.Errorf("error = %v, want ErrInvalidShare", err)
	}
}
