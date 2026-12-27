package testsupport

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

// Library is the text versions and the search index of one vault. It returns the answers set, and records the
// searches and the reads of a text in Calls.
type Library struct {
	Versions  host.TextVersionList
	Page      host.TextPage
	Range     host.TextRange
	Results   []host.SearchResult
	State     host.SearchState
	Functions host.SearchFunctions
	Calls     []Call
}

func (l *Library) record(ctx context.Context, call ...any) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	l.Calls = append(l.Calls, call)
	return nil
}

func (l *Library) ListVersions(ctx context.Context, _ string) (host.TextVersionList, error) {
	return l.Versions, ctx.Err()
}

func (l *Library) ReadText(ctx context.Context, path string, id domain.TextVersionID, cursor string) (host.TextPage, error) {
	return l.Page, l.record(ctx, "ReadText", path, id, cursor)
}

func (l *Library) ReadTextRange(ctx context.Context, path string, id domain.TextVersionID, start, length int) (host.TextRange, error) {
	return l.Range, l.record(ctx, "ReadTextRange", path, id, start, length)
}

func (l *Library) SearchText(ctx context.Context, query host.SearchResultQuery) ([]host.SearchResult, error) {
	return l.Results, l.record(ctx, "SearchText", query)
}

func (l *Library) StartSearch(ctx context.Context, start host.SearchStart) (string, error) {
	return l.State.ID, l.record(ctx, "StartSearch", start)
}

func (l *Library) GetSearch(ctx context.Context, id string, read host.SearchRead) (host.SearchState, error) {
	return l.State, l.record(ctx, "GetSearch", id, read)
}

func (l *Library) DeleteSearch(ctx context.Context, id string) error {
	return l.record(ctx, "DeleteSearch", id)
}

func (l *Library) ListSearchFunctions(ctx context.Context) (host.SearchFunctions, error) {
	return l.Functions, ctx.Err()
}
