package librarywire_test

import (
	"context"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/api"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/usecase/library"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/wire/librarywire"
)

type stubFileReader struct{}

func (s *stubFileReader) StatFile(_ context.Context, _ string) (domain.FileStat, error) {
	return domain.FileStat{}, nil
}

func (s *stubFileReader) Read(_ context.Context, _ string) ([]byte, domain.FileStat, error) {
	return nil, domain.FileStat{}, nil
}

func (s *stubFileReader) ReadRange(_ context.Context, _ string, _, _ int) (host.FileRange, error) {
	return host.FileRange{}, nil
}

type stubNoteLookup struct{}

func (s *stubNoteLookup) GetNotes(_ context.Context, _ []string) (map[string]domain.NoteRef, error) {
	return map[string]domain.NoteRef{}, nil
}

func (s *stubNoteLookup) ListNamedPaths(_ context.Context, _ string) ([]string, error) {
	return nil, nil
}

func (s *stubNoteLookup) ListPathsOfType(_ context.Context, _ domain.NoteType) ([]string, error) {
	return nil, nil
}

type stubVersionLister struct {
	listFn func(ctx context.Context, path string) (host.TextVersionList, error)
}

func (s *stubVersionLister) ListVersions(ctx context.Context, path string) (host.TextVersionList, error) {
	if s.listFn != nil {
		return s.listFn(ctx, path)
	}
	return host.TextVersionList{}, nil
}

type stubTextReader struct {
	readTextRangeFn func(ctx context.Context, path string, id domain.TextVersionID, start, length int) (host.TextRange, error)
}

func (s *stubTextReader) ReadText(_ context.Context, _ string, _ domain.TextVersionID, _ string) (host.TextPage, error) {
	return host.TextPage{}, nil
}

func (s *stubTextReader) ReadTextRange(ctx context.Context, path string, id domain.TextVersionID, start, length int) (host.TextRange, error) {
	if s.readTextRangeFn != nil {
		return s.readTextRangeFn(ctx, path, id, start, length)
	}
	return host.TextRange{}, nil
}

type stubTextSearch struct {
	searchFn func(ctx context.Context, query host.SearchResultQuery) ([]host.SearchResult, error)
}

func (s *stubTextSearch) SearchText(ctx context.Context, query host.SearchResultQuery) ([]host.SearchResult, error) {
	if s.searchFn != nil {
		return s.searchFn(ctx, query)
	}
	return nil, nil
}

func TestSearchAndReadLibrary(t *testing.T) {
	ucNil := library.New(&stubFileReader{}, &stubNoteLookup{}, &stubVersionLister{}, nil, nil)
	if _, err := librarywire.SearchLibrary(t.Context(), ucNil, api.LibrarySearchInput{Query: "tide"}); err == nil {
		t.Fatal("expected error when search port is nil")
	}
	if _, err := librarywire.ReadLibrary(t.Context(), ucNil, api.LibraryReadInput{Path: "books/a.pdf"}); err == nil {
		t.Fatal("expected error when texts port is nil")
	}

	ver := domain.TextVersion{Path: "books/a.pdf", PluginID: "ocr", Key: "v1", Kind: "ocr"}
	uc := library.New(
		&stubFileReader{},
		&stubNoteLookup{},
		&stubVersionLister{
			listFn: func(_ context.Context, _ string) (host.TextVersionList, error) {
				return host.TextVersionList{Versions: []domain.TextVersion{ver}, Live: ver.GetID()}, nil
			},
		},
		&stubTextReader{
			readTextRangeFn: func(_ context.Context, _ string, _ domain.TextVersionID, start, _ int) (host.TextRange, error) {
				return host.TextRange{
					Segments: []domain.TextSegment{{Text: "hello", Selector: domain.Selector(`{"page":2}`)}},
					Start:    start,
					Size:     5,
				}, nil
			},
		},
		&stubTextSearch{
			searchFn: func(_ context.Context, _ host.SearchResultQuery) ([]host.SearchResult, error) {
				return []host.SearchResult{
					{Path: "books/a.pdf", Text: "hello", Start: 0, Length: 5, Selector: `{"page":2}`},
					{Path: "notes/b.md", Text: "plain", Start: 0, Length: 5, Selector: ""},
				}, nil
			},
		},
	)

	searchOut, err := librarywire.SearchLibrary(t.Context(), uc, api.LibrarySearchInput{Query: "hello"})
	if err != nil {
		t.Fatalf("unexpected search error: %v", err)
	}
	if len(searchOut.Matches) != 2 || searchOut.Matches[0].Place == nil || searchOut.Matches[0].Place.Page != 2 || searchOut.Matches[1].Place != nil {
		t.Fatalf("unexpected search output: %+v", searchOut)
	}

	readOut, err := librarywire.ReadLibrary(t.Context(), uc, api.LibraryReadInput{Path: "books/a.pdf"})
	if err != nil {
		t.Fatalf("unexpected read error: %v", err)
	}
	if readOut.Text != "hello" || readOut.Length != 5 || len(readOut.Ranges) != 1 || readOut.Ranges[0].Place == nil || readOut.Ranges[0].Place.Page != 2 {
		t.Fatalf("unexpected read output: %+v", readOut)
	}
}
