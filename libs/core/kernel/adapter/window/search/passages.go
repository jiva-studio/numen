package search

import (
	"errors"
	"time"

	"connectrpc.com/connect"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/search"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

var errInvalidScope = errors.New("invalid search scope")

func readWindowQuery(request *v1.SearchTextRequest, mode search.Mode) (search.WindowQuery, error) {
	query := search.WindowQuery{
		Query: request.GetQuery(), Mode: mode, Limit: int(request.GetLimit()),
		ResultsPerSource: int(request.GetResultsPerSource()), PathPrefix: request.GetPathPrefix(),
	}
	for _, name := range request.GetKinds() {
		kind := domain.SourceKind(name)
		switch kind {
		case domain.KindFile, domain.KindNote:
		case domain.KindChat:
			if query.PathPrefix != "" {
				return search.WindowQuery{}, connect.NewError(connect.CodeInvalidArgument, errInvalidScope)
			}
		default:
			return search.WindowQuery{}, connect.NewError(connect.CodeInvalidArgument, errInvalidScope)
		}
		query.Kinds = append(query.Kinds, kind)
	}
	return query, nil
}

func writeWindowResult(hit domain.SearchResult, snippet search.Snippet, found search.FindTextOutput) *v1.SearchResult {
	result := &v1.SearchResult{Text: snippet.Text, MatchRanges: convertUnitRangesToWire(snippet.Ranges)}
	if hit.Collection != nil {
		result.Kind = string(hit.Kind)
		result.Title = hit.Collection.Title
		result.CollectionTarget = writeCollectionTarget(*hit.Collection)
		return result
	}
	result.Path = hit.Path
	result.PlaceLabel = hit.PlaceLabel
	result.ByteRange = &v1.Range{Start: checkedint.ClampInt32(hit.Start), End: checkedint.ClampInt32(hit.Start + hit.Length)}
	result.MatchLine = checkedint.ClampInt32(hit.MatchLine)
	result.Selector = string(hit.Selector)
	if noteRef, target := found.Notes[hit.Path]; target {
		result.Note = convertNoteToWire(noteRef)
		result.Type = convertNoteTypeToWire(found.Types[hit.Path])
		result.TabKind = found.TabKinds[hit.Path]
	}
	return result
}

func writeCollectionTarget(target domain.CollectionTarget) *v1.CollectionTarget {
	out := &v1.CollectionTarget{
		PluginId: target.PluginID, Collection: target.Collection, SourceId: target.SourceID,
		Selector: target.Selector, Revision: target.Revision, At: target.At.UTC().Format(time.RFC3339Nano),
		Author: target.Author,
	}
	if !target.Span.IsEmpty() {
		out.SourceSpan = &v1.Range{Start: checkedint.ClampInt32(target.Span.Start), End: checkedint.ClampInt32(target.Span.End)}
	}
	return out
}
