package wordmatch

import (
	"regexp"
	"strings"
)

const (
	bareRunes   = `0-9A-Za-z_\x1a\x{80}-\x{10FFFF}`
	syntaxRunes = `\s"()*^,{}`
)

// expressionPart matches a phrase in quotes, to its end or the end of the expression, or a word with the punctuation in and
// around it. A plus before a word joins it to the phrase before it, so it is not part of the word.
var expressionPart = regexp.MustCompile(`"[^"]*"?|[^+` + bareRunes + syntaxRunes + `]*[` + bareRunes + `][^` + syntaxRunes + `]*`)

var bareWord = regexp.MustCompile(`^[` + bareRunes + `]+$`)

// QuoteWords returns the FTS5 expression with each word that holds punctuation in quotes: FTS5 reads "state-function" without
// them as a column and "don't" as a syntax error. Phrases, prefixes, groups and the operators AND, OR, NOT and NEAR stay as
// they are.
func QuoteWords(expression string) string {
	return expressionPart.ReplaceAllStringFunc(expression, func(part string) string {
		if strings.HasPrefix(part, `"`) || bareWord.MatchString(part) {
			return part
		}
		return `"` + part + `"`
	})
}
