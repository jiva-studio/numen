package hostendpoint

import (
	"fmt"
	"math"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchquery"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchrun"
	searchqueryusecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/searchquery"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
)

func writeSearchState(page searchqueryusecase.Page) (*v1.SearchState, error) {
	r := page.Record
	results := make([]*v1.SearchResult, len(r.Results.Results))
	for i, one := range r.Results.Results {
		result, err := writeQueryResult(one)
		if err != nil {
			return nil, err
		}
		results[i] = result
	}
	return &v1.SearchState{
		Id: string(r.ID), IsRunning: r.IsRunning, IsPartial: r.IsPartial, IsStale: page.IsStale,
		Progress: &v1.SearchProgress{Step: searchrun.GetStepName(r.Step)},
		Results:  results, Errors: writeSearchProblems(r.Errors), Warnings: writeSearchWarnings(r.Results.Warnings),
		NextPageToken: page.NextPageToken, TotalResults: checkedint.ClampInt32(page.TotalResults),
		Reranks: writeSearchReranks(r.Results.Reranks), ScoreKind: getScoreKindName(r.Results.ScoreKind),
		Floor: r.Results.Floor, IndexGeneration: r.IndexGeneration,
	}, nil
}

func writeQueryResult(one searchquery.SearchResult) (*v1.SearchResult, error) {
	end := one.Start + one.Length
	if one.Start < 0 || one.Length < 0 || end > math.MaxInt32 || one.MatchLine < 0 || one.MatchLine > math.MaxInt32 {
		return nil, connect.NewError(connect.CodeOutOfRange, fmt.Errorf("the result of %s at %d+%d, line %d, exceeds the 32-bit range", one.Document.Path, one.Start, one.Length, one.MatchLine))
	}
	result := &v1.SearchResult{
		Path: one.Document.Path, Text: one.Text, PlaceLabel: one.PlaceLabel, MatchLine: int32(one.MatchLine),
		Selector: string(one.Selector), Kind: one.Document.Kind, Title: one.Document.Title, Score: one.Score,
		IsWholeFile: one.IsWholeFile(),
	}
	if !one.IsWholeFile() {
		result.ByteRange = &v1.Range{Start: checkedint.ClampInt32(one.Start), End: checkedint.ClampInt32(end)}
	}
	return result, nil
}

func writeSearchProblems(problems []searchrun.Problem) []*v1.SearchProblem {
	return convertList(problems, func(p searchrun.Problem) *v1.SearchProblem {
		return &v1.SearchProblem{
			Line: checkedint.ClampInt32(p.Line), Column: checkedint.ClampInt32(p.Column),
			EndLine: checkedint.ClampInt32(p.EndLine), EndColumn: checkedint.ClampInt32(p.EndColumn),
			Message: p.Message, Params: p.Params, Suggestion: p.Suggestion,
		}
	})
}

func writeSearchWarnings(warnings []searchquery.Warning) []*v1.SearchWarning {
	return convertList(warnings, func(w searchquery.Warning) *v1.SearchWarning {
		return &v1.SearchWarning{Message: w.Message, Params: w.Params}
	})
}

func writeSearchReranks(reports []searchquery.RerankReport) []*v1.SearchRerank {
	return convertList(reports, func(r searchquery.RerankReport) *v1.SearchRerank {
		return &v1.SearchRerank{
			ConnectionName: r.ConnectionName, SentCount: checkedint.ClampInt32(r.SentCount),
			ReusedCount: checkedint.ClampInt32(r.ReusedCount),
		}
	})
}

func getScoreKindName(kind searchquery.ScoreKind) string {
	switch kind {
	case searchquery.ScoreMeaning:
		return "meaning"
	case searchquery.ScoreWords:
		return "words"
	case searchquery.ScoreFused:
		return "fused"
	case searchquery.ScoreRerank:
		return "rerank"
	case searchquery.ScoreNone:
	}
	return "none"
}

func writeSearchFunctions(catalog searchquery.Catalog) []*v1.SearchFunction {
	return convertList(catalog.Functions, func(f searchquery.Function) *v1.SearchFunction {
		return &v1.SearchFunction{
			Name: f.Name, Kind: getFunctionKind(f), Level: getLevelName(f), Signatures: searchquery.FormatSignatures(f),
			Summary: f.Summary, Description: f.Description, Example: f.Example,
		}
	})
}

func getFunctionKind(f searchquery.Function) string {
	switch {
	case f.IsStage:
		return "stage"
	case f.IsVariable:
		return "variable"
	}
	return "function"
}

func getLevelName(f searchquery.Function) string {
	switch {
	case f.IsStage:
		return ""
	case f.Level == searchquery.LevelDocument:
		return "document"
	}
	return "chunk"
}

func convertList[From, To any](list []From, convert func(From) To) []To {
	out := make([]To, len(list))
	for i, one := range list {
		out[i] = convert(one)
	}
	return out
}
