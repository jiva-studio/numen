package celquery

import (
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchquery"
)

func TestAQueryTextReturnsPositionsAndRunesByOffset(t *testing.T) {
	text := newQueryText("ab\ncd  \n")
	for offset, want := range map[int]searchquery.Position{0: {Line: 1, Column: 1}, 3: {Line: 2, Column: 1}, 8: {Line: 3, Column: 1}} {
		if got := text.getPosition(offset); got != want {
			t.Errorf("getPosition(%d) = %+v, want %+v", offset, got, want)
		}
	}
	for _, offset := range []int{-1, len(text.runes)} {
		if got := text.getRune(offset); got != 0 {
			t.Errorf("getRune(%d) = %v, want 0", offset, got)
		}
	}
	if got := text.getLastRuneOffset(); got != 4 {
		t.Errorf("getLastRuneOffset = %d, want 4", got)
	}
	if got := newQueryText("   ").getLastRuneOffset(); got != -1 {
		t.Errorf("getLastRuneOffset of blanks = %d, want -1", got)
	}
}

func TestTheNameOfACallStartsBeforeItsParenthesis(t *testing.T) {
	text := newQueryText("  my_fn1 (x) + (y)")
	for offset, want := range map[int]int{0: 0, 9: 2, 15: 15} {
		if got := text.findNameStart(offset); got != want {
			t.Errorf("findNameStart(%d) = %d, want %d", offset, got, want)
		}
	}
	for r, want := range map[rune]bool{'_': true, 'a': true, '9': true, 'é': false} {
		if got := isNameRune(r); got != want {
			t.Errorf("isNameRune(%q) = %v, want %v", r, got, want)
		}
	}
}

func TestScanTextFindsUnbalancedParensOutsideTripleQuotes(t *testing.T) {
	scan := scanText(newQueryText(`("""hello \"world\" """))`))
	if len(scan.unclosedQuotes) != 0 || len(scan.openParens) != 0 || len(scan.closeParens) != 1 {
		t.Errorf("scan = %+v, want one unopened parenthesis", scan)
	}
}

func TestScanTextFindsAnUnclosedTripleQuote(t *testing.T) {
	scan := scanText(newQueryText(`"""unclosed triple`))
	if len(scan.unclosedQuotes) != 1 || scan.unclosedQuotes[0] != 0 {
		t.Errorf("scan = %+v, want an unclosed quote at 0", scan)
	}
	for text, want := range map[string]bool{`"""`: true, `""`: false, `""x`: false} {
		if got := isTripleQuote([]rune(text), 0); got != want {
			t.Errorf("isTripleQuote(%s) = %v, want %v", text, got, want)
		}
	}
}

func TestOnlyMatchingUnescapedQuotesEndAString(t *testing.T) {
	for _, text := range []string{
		`"a\"(b)"(`,
		`"""a\"""(b)"""(`,
		`"""a'''(b)"""(`,
		`"""(b)"""(`,
	} {
		scan := scanText(newQueryText(text))
		if len(scan.unclosedQuotes) != 0 || len(scan.closeParens) != 0 || len(scan.openParens) != 1 || scan.openParens[0] != len(text)-1 {
			t.Errorf("%q = %+v, want only the final parenthesis", text, scan)
		}
	}
}

func TestAnUnclosedTripleStringConsumesTheRestOfTheQuery(t *testing.T) {
	runes := []rune(`"""a(`)
	var scan textScan
	if end := scan.skipTripleString(runes, 0); end != len(runes) || len(scan.unclosedQuotes) != 1 || scan.unclosedQuotes[0] != 0 {
		t.Errorf("end = %d, scan = %+v", end, scan)
	}
}

func TestAFunctionNameCanStartAtTheFirstRune(t *testing.T) {
	for text, offset := range map[string]int{"f(": 1, "f (": 2, " (": 1, "(": 0} {
		want := 0
		if text == " (" {
			want = offset
		}
		if got := newQueryText(text).findNameStart(offset); got != want {
			t.Errorf("findNameStart(%q) = %d, want %d", text, got, want)
		}
	}
}
