package celquery

import (
	"reflect"
	"slices"
	"testing"

	"cel.dev/cel-go/common"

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
	for r, want := range map[rune]bool{'_': true, 'a': true, '1': true, ' ': false, '\u0301': true} {
		if got := isWordRune(r); got != want {
			t.Errorf("isWordRune(%q) = %v, want %v", r, got, want)
		}
	}
}

func TestTheQuotedRangeStopsAtTheNextLine(t *testing.T) {
	text := newQueryText("cafe\u0301\"open\n#")
	errs := []*common.Error{
		{Location: common.NewLocation(1, 6), Message: lexerErrorMessagePart},
		{Location: common.NewLocation(2, 0), Message: lexerErrorMessagePart},
		{Location: common.NewLocation(2, 0), Message: "unexpected token"},
	}
	problems, quoted := newSyntaxProblems(text, errs)
	want := []searchquery.Problem{
		{Position: text.getPosition(0), End: text.getPosition(5), Message: messageQuoteMissing, Params: map[string]string{paramText: "cafe\u0301"}},
		{Position: text.getPosition(11), Message: messageCharacter, Params: map[string]string{paramText: `"#"`}},
	}
	if !reflect.DeepEqual(problems, want) || !reflect.DeepEqual(quoted, []span{{start: 0, end: 10}}) {
		t.Errorf("problems = %+v, quoted = %+v", problems, quoted)
	}
}

func TestRepeatedDiagnosticsKeepDistinctPositionsRangesAndParameters(t *testing.T) {
	d := syntaxDiagnosis{text: newQueryText("a b")}
	for range 2 {
		d.add(0, 0, messageOutsideQuotes, map[string]string{paramText: "a"})
		d.add(0, 0, messageOutsideQuotes, map[string]string{paramText: "b"})
		d.add(0, 0, messageCharacter, map[string]string{paramText: "a"})
		d.add(0, 2, messageOutsideQuotes, map[string]string{paramText: "a"})
		d.add(2, 2, messageOutsideQuotes, map[string]string{paramText: "a"})
	}
	if len(d.problems) != 5 || d.problems[0].End != (searchquery.Position{}) || d.problems[3].End != d.text.getPosition(2) {
		t.Errorf("problems = %+v, want five distinct diagnostics with only the fourth spanning a range", d.problems)
	}
}

func TestOnlyHorizontalSpaceJoinsConsecutiveLexerErrors(t *testing.T) {
	for _, test := range []struct {
		text string
		want bool
	}{
		{"a b", true}, {"a\tb", true}, {"a \t b", true},
		{"a\nb", false}, {"a + b", false}, {"a\t b\nc", false}, {"a #", false},
	} {
		d := syntaxDiagnosis{text: newQueryText(test.text)}
		last := len(d.text.runes) - 1
		if got := d.isSameRun(0, last); got != test.want {
			t.Errorf("isSameRun for %q = %t, want %t", test.text, got, test.want)
		}
		if d.isSameRun(last, 0) || d.isSameRun(0, 0) {
			t.Errorf("out of order offsets joined for %q", test.text)
		}
	}
}

func TestTheParserDoesNotRepeatALexerErrorAtTheEnd(t *testing.T) {
	text := newQueryText("a && #")
	d := syntaxDiagnosis{text: text}
	d.addLexerProblems([]syntaxError{{offset: 5}})
	d.addParserProblem(syntaxError{offset: 5, message: "unexpected token"})
	d.addParserProblem(syntaxError{offset: 6, message: "unexpected end"})
	if len(d.problems) != 1 || d.problems[0].Message != messageCharacter || len(d.generic) != 0 {
		t.Errorf("problems = %+v, generic = %+v, want only the unexpected character", d.problems, d.generic)
	}
}

func TestTheParserDistinguishesAnUnexpectedTokenFromATrailingOperator(t *testing.T) {
	for _, test := range []struct {
		text   string
		offset int
		want   string
	}{
		{"a.b", 1, messageUnexpected},
		{"a ) b", 2, messageParenUnopened},
		{"a && ", 5, messageTrailingOp},
		{"==", 2, messageTrailingOp},
	} {
		text := newQueryText(test.text)
		d := syntaxDiagnosis{text: text, scan: scanText(text)}
		d.addParserProblem(syntaxError{offset: test.offset, message: "unexpected input 'b'"})
		all := slices.Concat(d.problems, d.generic)
		if len(all) != 1 || all[0].Message != test.want {
			t.Errorf("%q at %d = %+v, want %q", test.text, test.offset, all, test.want)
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

func TestTheEndOfAQueryIdentifiesTheMissingPart(t *testing.T) {
	for _, test := range []struct {
		text   string
		offset int
		want   string
		column int
	}{
		{"title.", 5, messageTrailingDot, 6},
		{"title. ", 7, messageTrailingDot, 6},
		{"words(", 6, messageParenUnclosed, 6},
		{"words(  ", 8, messageParenUnclosed, 6},
		{"title[ ", 7, messageEndsTooEarly, 7},
		{"title[", 6, messageEndsTooEarly, 7},
		{"title == ", 9, messageTrailingOp, 7},
	} {
		text := newQueryText(test.text)
		d := syntaxDiagnosis{text: text, scan: scanText(text)}
		d.addParserProblem(syntaxError{offset: test.offset, message: "unexpected end"})
		all := slices.Concat(d.problems, d.generic)
		if len(all) != 1 || all[0].Message != test.want || all[0].Position.Column != test.column {
			t.Errorf("%q at %d = %+v, want %s at column %d", test.text, test.offset, all, test.want, test.column)
		}
	}
}

func TestMissingClosingParenthesisPointsToTheOpeningOne(t *testing.T) {
	text := newQueryText("words(\"x\" && title")
	d := syntaxDiagnosis{text: text, scan: scanText(text)}
	d.addParserProblem(syntaxError{offset: 10, message: messageMissingParen})
	if len(d.problems) != 1 || d.problems[0].Message != messageParenUnclosed || d.problems[0].Position.Column != 6 {
		t.Errorf("missing closing parenthesis = %+v, want column 6", d.problems)
	}
}

func TestAnUnclosedStringSuppressesTheGenericEndError(t *testing.T) {
	d := syntaxDiagnosis{text: newQueryText("words(\"x")}
	d.addQuoteProblem(6)
	d.addEndProblem()
	if len(d.problems) != 1 || d.problems[0].Message != messageQuoteUnclosed || len(d.generic) != 0 {
		t.Errorf("quoted input = %+v, generic = %+v", d.problems, d.generic)
	}
}

func TestUnexpectedInputAfterAConditionNeedsAJoin(t *testing.T) {
	text := newQueryText("true false")
	errs := []*common.Error{{Location: common.NewLocation(1, 5), Message: "mismatched input 'false' expecting <EOF>"}}
	problems, _ := newSyntaxProblems(text, errs)
	want := []searchquery.Problem{{Position: searchquery.Position{Line: 1, Column: 6}, Message: messageMissingJoin, Params: map[string]string{paramText: "false"}}}
	if !reflect.DeepEqual(problems, want) {
		t.Errorf("missing join = %+v, want %+v", problems, want)
	}
}

func TestAnIsolatedLexerErrorKeepsItsCharacter(t *testing.T) {
	text := newQueryText("a#b")
	d := syntaxDiagnosis{text: text}
	d.addLexerProblems([]syntaxError{{offset: 1}})
	want := []searchquery.Problem{{Position: searchquery.Position{Line: 1, Column: 2}, Message: messageCharacter, Params: map[string]string{paramText: `"#"`}}}
	if !reflect.DeepEqual(d.problems, want) {
		t.Errorf("isolated error = %+v, want %+v", d.problems, want)
	}
}
