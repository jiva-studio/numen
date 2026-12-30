package searchrun

import (
	"errors"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchquery"
)

// The messages of the queries that failed as a whole.
const (
	messageNoMeaningSource = "searchQuery.noMeaningSource"
	messageNoLinks         = "searchQuery.noLinks"
	messageNoReranker      = "searchQuery.noReranker"
	messageFunctionFailed  = "searchQuery.functionFailed"
)

// ReadProblems returns the problems of an error of a query: each problem of a *searchquery.ParseError with
// its position, each row a *searchquery.RerankError names and any other error as one problem without position.
func ReadProblems(err error) []Problem {
	if rerank, isRerankError := errors.AsType[*searchquery.RerankError](err); isRerankError {
		problems := make([]Problem, len(rerank.Failures))
		for i, failure := range rerank.Failures {
			problems[i] = Problem{Message: failure.Message, Params: failure.Params}
		}
		return problems
	}
	parseErr, isParseError := errors.AsType[*searchquery.ParseError](err)
	if !isParseError {
		return []Problem{newFailureProblem(err)}
	}
	problems := make([]Problem, len(parseErr.Problems))
	for i, p := range parseErr.Problems {
		problems[i] = Problem{
			Line: p.Position.Line, Column: p.Position.Column, EndLine: p.End.Line, EndColumn: p.End.Column,
			Message: p.Message, Params: p.Params, Suggestion: p.Suggestion,
		}
	}
	return problems
}

func newFailureProblem(err error) Problem {
	if limit, ok := errors.AsType[*searchquery.LimitError](err); ok {
		return Problem{Message: limit.Message, Params: limit.Params}
	}
	if function, ok := errors.AsType[*searchquery.FunctionError](err); ok {
		return Problem{Message: messageFunctionFailed, Params: map[string]string{
			"function": function.Function, "reason": function.Err.Error(),
		}}
	}
	switch {
	case errors.Is(err, searchquery.ErrNoMeaningSource):
		return Problem{Message: messageNoMeaningSource}
	case errors.Is(err, searchquery.ErrNoLinks):
		return Problem{Message: messageNoLinks}
	case errors.Is(err, searchquery.ErrNoReranker):
		return Problem{Message: messageNoReranker}
	}
	return Problem{Message: err.Error()}
}
