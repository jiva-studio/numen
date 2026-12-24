// Package search provides search services for the editor window.
package search

import (
	"context"
	"errors"
	"slices"
	"time"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchsource"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/convert"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/rpcerror"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/searchwire"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/search"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/searchcancel"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

type VaultProvider interface {
	GetCurrentVault() domain.Vault
}

// Source is the search source that fills the index.
type Source interface {
	// Describe is the description every vector of the source belongs to.
	Describe() searchsource.Description
}

// IndexStats reads what the index of a vault holds, with the model of the search source. A nil Source
// is an installation with no search source.
type IndexStats struct {
	Stats  *search.Stats
	Source Source
}

// Handler answers SearchService over the shown vault.
type Handler struct {
	numenv1connect.UnimplementedSearchServiceHandler

	vaults    VaultProvider
	findNames *search.FindNames
	findText  *search.FindText
	searches  *searchcancel.Searches
	stats     IndexStats
}

// NewHandler is the handler of SearchService over the names, the text and the index of the shown vault.
func NewHandler(
	vaults VaultProvider, names *search.FindNames, texts *search.FindText, searches *searchcancel.Searches, stats IndexStats,
) *Handler {
	return &Handler{vaults: vaults, findNames: names, findText: texts, searches: searches, stats: stats}
}

// errNoMode is a search that named no mode to ask it in.
var errNoMode = errors.New("a search requires a mode")

// SearchNames hands the client the names in the vault that match what was
// typed: a note's own title, and the headings inside notes. A window standing
// on nothing holds no names.
func (h *Handler) SearchNames(
	ctx context.Context, r *connect.Request[v1.SearchNamesRequest],
) (*connect.Response[v1.SearchNamesResponse], error) {
	showing := h.vaults.GetCurrentVault()
	if showing.ID == "" {
		return connect.NewResponse(&v1.SearchNamesResponse{}), nil
	}
	ctx, done := h.searches.Start(ctx, r.Msg.GetSearchId())
	defer done()
	if err := ctx.Err(); err != nil {
		return nil, connect.NewError(connect.CodeCanceled, err)
	}
	if r.Msg.GetCollectionFilter().GetBeforeGroupId() != "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("unsupported source boundary"))
	}
	scope, err := searchwire.ReadScope(r.Msg.GetKinds(), r.Msg.GetCollectionFilter(), "")
	if err != nil {
		return nil, err
	}
	found, err := h.findNames.ExecuteScoped(ctx, showing, r.Msg.GetQuery(), int(r.Msg.GetLimit()), search.Parameters{Kinds: scope.Kinds, PluginPrefix: scope.Prefix, ExcludePrefix: scope.ExcludePrefix})
	if errors.Is(err, context.Canceled) {
		return nil, connect.NewError(connect.CodeCanceled, err)
	}
	if err != nil {
		return nil, rpcerror.NewInternalError(err)
	}
	tabKinds := found.TabKinds
	out := &v1.SearchNamesResponse{Matches: make([]*v1.NameMatch, 0, len(found.Matches))}
	for _, m := range found.Matches {
		titled := &v1.NameMatch{
			Note:    &v1.Note{Path: m.Path, Title: m.Title},
			Ranges:  convertUnitRangesToWire(m.Ranges),
			Type:    convertNoteTypeToWire(m.Type),
			TabKind: tabKinds[m.Path],
		}
		if target := searchwire.WriteTarget(m.Path, "", time.Time{}); target != nil {
			titled.Note = nil
			titled.Target = target
			titled.Title = m.Title
		}
		if m.Heading != "" {
			titled.Heading = &v1.Heading{Text: m.Heading, Line: checkedint.ClampInt32(m.Line)}
		}
		out.Matches = append(out.Matches, titled)
	}
	return connect.NewResponse(out), nil
}

// SearchText returns the text of the vault that matches the query.
// The client chooses the search mode, so a client that shows the written form
// and the meaning separately issues two requests, one per list.
// A window with no open vault has no text and returns no search results.
func (h *Handler) SearchText(
	ctx context.Context, r *connect.Request[v1.SearchTextRequest],
) (*connect.Response[v1.SearchTextResponse], error) {
	showing := h.vaults.GetCurrentVault()
	if showing.ID == "" {
		return connect.NewResponse(&v1.SearchTextResponse{}), nil
	}

	mode, named := ConvertSearchModeFromWire(r.Msg.GetMode())
	if !named {
		return nil, connect.NewError(connect.CodeInvalidArgument, errNoMode)
	}

	ctx, done := h.searches.Start(ctx, r.Msg.GetSearchId())
	defer done()
	if err := ctx.Err(); err != nil {
		return nil, connect.NewError(connect.CodeCanceled, err)
	}
	if r.Msg.GetCollectionFilter().GetBeforeGroupId() != "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("unsupported source boundary"))
	}
	scope, err := searchwire.ReadScope(r.Msg.GetKinds(), r.Msg.GetCollectionFilter(), r.Msg.GetGroupId())
	if err != nil {
		return nil, err
	}
	parameters := search.GetTypingParameters(mode, int(r.Msg.GetLimit()))
	parameters.Kinds = scope.Kinds
	if slices.Contains(scope.Kinds, domain.KindPlugin) {
		parameters.Each = search.GetResultsPerSource(int(r.Msg.GetResultsPerSource()), parameters.Limit)
	}
	parameters.PluginPrefix = scope.Prefix
	parameters.ExcludePrefix = scope.ExcludePrefix
	found, err := h.findText.ExecuteScoped(ctx, showing, r.Msg.GetQuery(), parameters)
	if errors.Is(err, context.Canceled) {
		return nil, connect.NewError(connect.CodeCanceled, err)
	}
	if err != nil {
		return nil, rpcerror.NewInternalError(err)
	}

	out := &v1.SearchTextResponse{Results: make([]*v1.SearchResult, 0, len(found.Results))}
	for i, p := range found.Results {
		snippet := found.Snippets[i]
		result := &v1.SearchResult{
			Path:        p.Path,
			Text:        snippet.Text,
			MatchRanges: convertUnitRangesToWire(snippet.Ranges),
			PlaceLabel:  p.PlaceLabel,
			ByteRange:   &v1.Range{Start: checkedint.ClampInt32(p.Start), End: checkedint.ClampInt32(p.Start + p.Length)},
			MatchLine:   checkedint.ClampInt32(p.MatchLine),
			Selector:    string(p.Selector),
		}
		// A source that is not a note is absent, and a window offering to open notes offers none for it.
		if target := searchwire.WriteTarget(p.Path, p.Author, p.WrittenAt); target != nil {
			result.Path = ""
			result.Target = target
			result.Title = p.Title
		}
		if noteRef, target := found.Notes[p.Path]; target {
			result.Note = convertNoteToWire(noteRef)
			result.Type = convertNoteTypeToWire(found.Types[p.Path])
			result.TabKind = found.TabKinds[p.Path]
		}
		out.Results = append(out.Results, result)
	}
	return connect.NewResponse(out), nil
}

// CancelSearch cancels the context of the SearchNames or SearchText call that carries the search id.
// The window sends it when it aborts the call, because an aborted request does not end the context of
// the call.
func (h *Handler) CancelSearch(
	_ context.Context, r *connect.Request[v1.CancelSearchRequest],
) (*connect.Response[v1.CancelSearchResponse], error) {
	h.searches.Cancel(r.Msg.GetSearchId())
	return connect.NewResponse(&v1.CancelSearchResponse{}), nil
}

// GetIndexStats answers what the index of the shown vault holds, with the model in use. A window with no
// search source answers NO_SEARCH_SOURCE, and one showing no vault NO_VAULT.
func (h *Handler) GetIndexStats(
	ctx context.Context, _ *connect.Request[v1.GetIndexStatsRequest],
) (*connect.Response[v1.GetIndexStatsResponse], error) {
	var model searchsource.Description
	if h.stats.Source != nil {
		model = h.stats.Source.Describe()
	}
	if !model.IsDescribed() {
		return connect.NewResponse(&v1.GetIndexStatsResponse{Error: v1.ErrorCode_ERROR_CODE_NO_SEARCH_SOURCE}), nil
	}
	showing := h.vaults.GetCurrentVault()
	if showing.ID == "" {
		return connect.NewResponse(&v1.GetIndexStatsResponse{Error: v1.ErrorCode_ERROR_CODE_NO_VAULT}), nil
	}
	stats, err := h.stats.Stats.Execute(ctx, showing, model)
	if err != nil {
		return nil, rpcerror.NewInternalError(err)
	}
	return connect.NewResponse(convert.ConvertIndexStatsToWire(stats)), nil
}

func convertNoteTypeToWire(noteType domain.NoteType) string {
	if noteType == domain.TypeNote {
		return ""
	}
	return string(noteType)
}

func convertNoteToWire(n domain.NoteRef) *v1.Note {
	return &v1.Note{Path: n.Path, Title: n.Title}
}

// ConvertSearchModeFromWire is the mode the client named, as the use case names it, and whether it
// named one at all.
func ConvertSearchModeFromWire(mode v1.SearchMode) (search.Mode, bool) {
	switch mode {
	case v1.SearchMode_SEARCH_MODE_WORDS:
		return search.Lexical, true
	case v1.SearchMode_SEARCH_MODE_MEANING:
		return search.Sources, true
	case v1.SearchMode_SEARCH_MODE_NAMES:
		return search.ByName, true
	case v1.SearchMode_SEARCH_MODE_HYBRID:
		return search.Hybrid, true
	default:
		return search.Hybrid, false
	}
}

func convertUnitRangesToWire(pos []domain.UnitRange) []*v1.Range {
	out := make([]*v1.Range, 0, len(pos))
	for _, span := range pos {
		out = append(out, &v1.Range{Start: checkedint.ClampInt32(span.Start), End: checkedint.ClampInt32(span.End)})
	}
	return out
}
