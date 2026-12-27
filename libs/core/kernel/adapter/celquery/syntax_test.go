package celquery

import (
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchquery"
)

func TestASpanIncludesBothItsEnds(t *testing.T) {
	for offset, want := range map[int]bool{1: false, 2: true, 5: true, 6: false} {
		if got := (span{start: 2, end: 5}).hasOffset(offset); got != want {
			t.Errorf("hasOffset(%d) = %v, want %v", offset, got, want)
		}
	}
	text := newQueryText("line1\nline2")
	for line, want := range map[int]bool{1: false, 2: true} {
		if got := isInsideAny(text, []span{{start: 6, end: 10}}, searchquery.Position{Line: line, Column: 1}); got != want {
			t.Errorf("isInsideAny(line %d) = %v, want %v", line, got, want)
		}
	}
}

func TestIsWordRuneAcceptsLettersAndDigits(t *testing.T) {
	for r, want := range map[rune]bool{'_': true, 'a': true, '1': true, ' ': false} {
		if got := isWordRune(r); got != want {
			t.Errorf("isWordRune(%q) = %v, want %v", r, got, want)
		}
	}
}

func TestAnOpenQuoteAfterInIsReportedAsUnclosed(t *testing.T) {
	problems := mustParseProblems(t, `title in"abc`)
	if len(problems) == 0 || problems[0].Message != messageQuoteUnclosed {
		t.Errorf("problems = %+v, want %q", problems, messageQuoteUnclosed)
	}
}

func TestWordsAndSymbolsOutsideQuotesAreSeparateProblems(t *testing.T) {
	if problems := mustParseProblems(t, "привет\tмир & #"); len(problems) < 2 {
		t.Errorf("problems = %+v, want at least 2", problems)
	}
}

func TestAnUnknownNameAfterAnUnclosedQuoteIsReported(t *testing.T) {
	const query = "title == \"unclosed\nunknownVar == 1"
	checkProblem(t, query, messageQuoteUnclosed)
	checkProblem(t, query, "Unknown name unknownVar")
}

func TestAnUnexpectedTokenIsReported(t *testing.T) {
	checkProblem(t, `title == ]`, "is not expected here")
}
