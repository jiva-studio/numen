package wordmatch_test

import (
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index/wordmatch"
)

func TestQuoteWords_QuotesOnlyWordsWithPunctuation(t *testing.T) {
	t.Parallel()
	for expression, want := range map[string]string{
		"":                             "",
		"tide":                         "tide",
		"Бхагавад-гита":                `"Бхагавад-гита"`,
		"don't":                        `"don't"`,
		"C++":                          `"C++"`,
		"#river":                       `"#river"`,
		"state-func*":                  `"state-func"*`,
		"river NOT salt-lake":          `river NOT "salt-lake"`,
		"(sea-tide OR lake) AND moon*": `("sea-tide" OR lake) AND moon*`,
		"NEAR(sea-tide moon, 3)":       `NEAR("sea-tide" moon, 3)`,
		"NEAR(tide moon,3)":            "NEAR(tide moon,3)",
		`"sea-tide moon" low-water`:    `"sea-tide moon" "low-water"`,
		"gray + heron":                 "gray + heron",
		"gray +heron":                  "gray +heron",
		`"sea-tide`:                    `"sea-tide`,
	} {
		if got := wordmatch.QuoteWords(expression); got != want {
			t.Errorf("QuoteWords(%q) = %q, want %q", expression, got, want)
		}
	}
}

func TestMatchWords_MatchesAWordWithPunctuation(t *testing.T) {
	t.Parallel()
	got := matchWords(t, "Бхагавад-гита", "Бхагавад-гита как она есть", "гита без первого слова")

	if !slices.Equal(got, []bool{true, false}) {
		t.Errorf("a word with a hyphen matched %v, want only the text that has it", got)
	}
}
