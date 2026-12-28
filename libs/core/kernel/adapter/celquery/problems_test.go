package celquery

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"cel.dev/cel-go/common/operators"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchquery"
	"github.com/jiva-studio/numen/libs/shared/protocol/texts"
)

func mustParseProblems(t *testing.T, text string) []searchquery.Problem {
	t.Helper()
	_, err := parseRawQuery(text)
	pe, ok := errors.AsType[*searchquery.ParseError](err)
	if !ok {
		t.Fatalf("%q returned %v, want *searchquery.ParseError", text, err)
	}
	return pe.Problems
}

func checkProblem(t *testing.T, query, want string) {
	t.Helper()
	problems := mustParseProblems(t, query)
	sentence := texts.GetSearchProblemText(want, nil)
	if !slices.ContainsFunc(problems, func(p searchquery.Problem) bool {
		return strings.Contains(texts.GetSearchProblemText(p.Message, p.Params), sentence)
	}) {
		t.Errorf("%q returned %+v, want a message with %q", query, problems, sentence)
	}
}

func TestAnUnknownNameIsReportedInEveryPlaceOfAQuery(t *testing.T) {
	for query, want := range map[string]string{
		`title in [ghost]`:             "Unknown name ghost",
		`title()`:                      "Unknown function title",
		`meaning("a").bogusStage(1)`:   "Unknown stage bogusStage",
		`unknownVar.bogusMethod("a")`:  "Unknown name unknownVar",
		`title.bogusMethod("a")`:       "Unknown function bogusMethod",
		`unknownFn("a").bogusStage(1)`: "Unknown function unknownFn",
	} {
		checkProblem(t, query, want)
	}
}

func TestAnInternalOperatorOfTheParserIsNotAFunctionName(t *testing.T) {
	if !isOperator(operators.NotStrictlyFalse) {
		t.Error("isOperator(NotStrictlyFalse) = false, want true")
	}
}
