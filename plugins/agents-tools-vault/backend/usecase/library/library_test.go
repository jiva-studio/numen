package library

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

type stubNoteLookupWithFn struct {
	getNotesFn func(ctx context.Context, paths []string) (map[string]domain.NoteRef, error)
}

func (s *stubNoteLookupWithFn) GetNotes(ctx context.Context, paths []string) (map[string]domain.NoteRef, error) {
	if s.getNotesFn != nil {
		return s.getNotesFn(ctx, paths)
	}
	return map[string]domain.NoteRef{}, nil
}

func (s *stubNoteLookupWithFn) ListNamedPaths(_ context.Context, _ string) ([]string, error) {
	return nil, nil
}

func (s *stubNoteLookupWithFn) ListPathsOfType(_ context.Context, _ domain.NoteType) ([]string, error) {
	return nil, nil
}

type stubTextSearchWithFn struct {
	searchFn func(ctx context.Context, query host.SearchResultQuery) ([]host.SearchResult, error)
}

func (s *stubTextSearchWithFn) SearchText(ctx context.Context, query host.SearchResultQuery) ([]host.SearchResult, error) {
	if s.searchFn != nil {
		return s.searchFn(ctx, query)
	}
	return nil, nil
}

func TestSearchRejectsUnsupportedScopesBeforeDispatch(t *testing.T) {
	for _, tc := range []struct {
		query Query
		want  error
	}{
		{query: Query{Query: "wolves", IncludeCurrentChat: true}, want: errCurrentChat},
		{query: Query{Query: "wolves", IncludeCurrentChat: true, CurrentChatID: "active", RunID: "run", Kinds: []string{"file", "chat"}}, want: errCurrentChat},
		{query: Query{Query: "wolves", Kinds: []string{"chat"}, Folder: "notes"}, want: errChatFolder},
	} {
		uc := New(nil, nil, nil, nil, nil)
		if _, err := uc.Search(t.Context(), tc.query); !errors.Is(err, tc.want) {
			t.Errorf("scope %+v: got %v, want %v", tc.query, err, tc.want)
		}
	}
}

func TestImplicitSearchKeepsFileAndNoteResults(t *testing.T) {
	search := &stubTextSearchWithFn{searchFn: func(_ context.Context, query host.SearchResultQuery) ([]host.SearchResult, error) {
		if !slices.Equal(query.Kinds, []domain.SourceKind{"note", "file", "collection"}) ||
			query.CollectionFilter == nil || query.CollectionFilter.Collection != "chats" {
			t.Fatalf("implicit scope: %+v", query)
		}
		return []host.SearchResult{{Path: "note.md"}, {Path: "book.epub", Selector: `{"cfi":"chapter"}`, PlaceLabel: "Wolves"}}, nil
	}}
	uc := New(nil, &stubNoteLookupWithFn{}, nil, nil, search)
	for _, kinds := range [][]string{nil, {}} {
		got, err := uc.Search(t.Context(), Query{Query: "wolves", Kinds: kinds})
		if err != nil || len(got) != 2 || got[0].File.Path != "note.md" || got[1].File.Path != "book.epub" {
			t.Fatalf("implicit scope: %+v, %v", got, err)
		}
	}
}

func TestImplicitSearchReportsInvalidQuery(t *testing.T) {
	calls := 0
	search := &stubTextSearchWithFn{searchFn: func(_ context.Context, query host.SearchResultQuery) ([]host.SearchResult, error) {
		calls++
		if query.CollectionFilter == nil {
			t.Fatal("missing collection filter")
		}
		return nil, host.ErrInvalidQuery
	}}
	uc := New(nil, nil, nil, nil, search)
	_, err := uc.Search(t.Context(), Query{Query: "wolves", CurrentChatID: "active", RunID: "run", Limit: 2})
	if !errors.Is(err, host.ErrInvalidQuery) || calls != 1 {
		t.Fatalf("search calls = %d, error = %v", calls, err)
	}
}

func TestSearchDoesNotRetryAnExplicitOrDeniedScope(t *testing.T) {
	for _, tc := range []struct {
		query Query
		err   error
	}{
		{Query{Query: "wolves", Kinds: []string{"chat"}}, host.ErrInvalidQuery},
		{Query{Query: "wolves", CurrentChatID: "active", RunID: "run", IncludeCurrentChat: true}, host.ErrInvalidQuery},
		{Query{Query: "wolves"}, host.ErrPermissionDenied},
		{Query{Query: "wolves"}, context.Canceled},
	} {
		calls := 0
		search := &stubTextSearchWithFn{searchFn: func(context.Context, host.SearchResultQuery) ([]host.SearchResult, error) {
			calls++
			return nil, tc.err
		}}
		_, err := New(nil, nil, nil, nil, search).Search(t.Context(), tc.query)
		if !errors.Is(err, tc.err) || calls != 1 {
			t.Fatalf("scope %+v: calls=%d, err=%v", tc.query, calls, err)
		}
	}
}

func TestSearchOfTheCurrentChatSaysWhyItHasNoEarlierMessages(t *testing.T) {
	for err, want := range map[error]string{
		host.ErrRunUnpublished:     "the current conversation is not indexed yet",
		host.ErrCollectionDisabled: "Index chats is off",
	} {
		search := &stubTextSearchWithFn{searchFn: func(context.Context, host.SearchResultQuery) ([]host.SearchResult, error) {
			return nil, err
		}}
		_, got := New(nil, nil, nil, nil, search).Search(t.Context(),
			Query{Query: "wolves", CurrentChatID: "active", RunID: "run", IncludeCurrentChat: true})
		if !errors.Is(got, err) || !strings.Contains(got.Error(), want) {
			t.Errorf("got %v, want %v saying %q", got, err, want)
		}
	}
}

func TestSearchPassesTheCurrentChatBeforeSelectingCandidates(t *testing.T) {
	for _, earlier := range []bool{false, true} {
		search := &stubTextSearchWithFn{searchFn: func(_ context.Context, query host.SearchResultQuery) ([]host.SearchResult, error) {
			want := host.CollectionFilter{PluginID: "md.numen.agents.chat.history", Collection: "chats", ExcludeGroupID: "active"}
			if earlier {
				want = host.CollectionFilter{PluginID: "md.numen.agents.chat.history", Collection: "chats", OnlyGroupID: "active", BeforeRunID: "run"}
			}
			if query.CollectionFilter == nil || *query.CollectionFilter != want ||
				query.Limit != 1 || !slices.Equal(query.Kinds, []domain.SourceKind{"collection"}) {
				t.Fatalf("scope: %+v", query)
			}
			return nil, nil
		}}
		uc := New(nil, nil, nil, nil, search)
		_, err := uc.Search(t.Context(), Query{Query: "wolves", Limit: 1, Kinds: []string{"chat"},
			CurrentChatID: "active", RunID: "run", IncludeCurrentChat: earlier})
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestSearchKeepsRankedFileAndChatAddresses(t *testing.T) {
	const chatID = "00000000-0000-4000-8000-000000000001"
	const messageID = "00000000-0000-4000-8000-000000000002"
	target := host.CollectionTarget{PluginID: "md.numen.agents.chat.history", Collection: "chats",
		GroupID: chatID, SourceID: messageID, Author: "user", At: "2026-12-24T09:00:00Z"}
	title := target
	title.SourceID = ""
	results := []host.SearchResult{
		{Collection: &target, Title: "Wolves", Text: "a pack of canines"},
		{Path: "atlas.pdf", Start: 2, Length: 3, Selector: `{"page":4}`},
		{Collection: &title, Title: "Wolves", Text: "Wolves"},
	}
	matches, err := getMatches(results, map[string]string{"atlas.pdf": "atlas"})
	if err != nil || len(matches) != 3 || matches[0].URI != "numen://chat/"+chatID+"/"+messageID ||
		matches[0].Collection != &target || matches[0].File != nil || matches[2].File != nil ||
		matches[1].Collection != nil || matches[1].File == nil || matches[1].File.Place.Page != 4 ||
		matches[1].URI != "numen:atlas.pdf?start=2&length=3" || matches[2].URI != "numen://chat/"+chatID {
		t.Fatalf("matches: %+v, %v", matches, err)
	}
}

func TestSearchRejectsCollectionResultsFromAnotherOwner(t *testing.T) {
	target := &host.CollectionTarget{PluginID: "other", Collection: "chats", SourceID: "00000000-0000-4000-8000-000000000001"}
	if _, err := getMatches([]host.SearchResult{{Collection: target}}, nil); !errors.Is(err, errInvalidChat) {
		t.Fatalf("unexpected collection: %v", err)
	}
}

func TestSearch(t *testing.T) {
	errSearch := errors.New("search failed")
	errNotes := errors.New("notes failed")

	t.Run("empty query returns empty slice without calling search", func(t *testing.T) {
		uc := New(&stubFileReader{}, &stubNoteLookup{}, &stubVersionLister{}, &stubTextReader{}, nil)
		matches, err := uc.Search(t.Context(), Query{Query: "   "})
		if err != nil || len(matches) != 0 {
			t.Fatalf("Search = (%+v, %v), want ([], nil)", matches, err)
		}
	})

	t.Run("nil search port returns no library error", func(t *testing.T) {
		uc := New(&stubFileReader{}, &stubNoteLookup{}, &stubVersionLister{}, &stubTextReader{}, nil)
		_, err := uc.Search(t.Context(), Query{Query: "tide"})
		if !errors.Is(err, errNoLibrary) {
			t.Fatalf("got error %v, want %v", err, errNoLibrary)
		}
	})

	t.Run("search error is wrapped", func(t *testing.T) {
		search := &stubTextSearchWithFn{
			searchFn: func(_ context.Context, _ host.SearchResultQuery) ([]host.SearchResult, error) {
				return nil, errSearch
			},
		}
		uc := New(&stubFileReader{}, &stubNoteLookup{}, &stubVersionLister{}, &stubTextReader{}, search)
		_, err := uc.Search(t.Context(), Query{Query: "tide"})
		if !errors.Is(err, errSearch) {
			t.Fatalf("got error %v, want wrapped %v", err, errSearch)
		}
	})

	t.Run("getTitles error is wrapped", func(t *testing.T) {
		search := &stubTextSearchWithFn{
			searchFn: func(_ context.Context, _ host.SearchResultQuery) ([]host.SearchResult, error) {
				return []host.SearchResult{{Path: "notes/a.md", Text: "tide"}}, nil
			},
		}
		notes := &stubNoteLookupWithFn{
			getNotesFn: func(_ context.Context, _ []string) (map[string]domain.NoteRef, error) {
				return nil, errNotes
			},
		}
		uc := New(&stubFileReader{}, notes, &stubVersionLister{}, &stubTextReader{}, search)
		_, err := uc.Search(t.Context(), Query{Query: "tide"})
		if !errors.Is(err, errNotes) {
			t.Fatalf("got error %v, want wrapped %v", err, errNotes)
		}
	})

	t.Run("maps kinds, folder prefix, titles, and selectors", func(t *testing.T) {
		var gotQuery host.SearchResultQuery
		var gotNotePaths []string
		search := &stubTextSearchWithFn{
			searchFn: func(_ context.Context, query host.SearchResultQuery) ([]host.SearchResult, error) {
				gotQuery = query
				return []host.SearchResult{
					{
						Path:       "notes/a.md",
						Text:       "note passage",
						Start:      10,
						Length:     12,
						MatchLine:  2,
						Selector:   "",
						PlaceLabel: "ignored",
					},
					{
						Path:       "books/book.epub",
						Text:       "chapter passage",
						Start:      20,
						Length:     15,
						MatchLine:  0,
						Selector:   `{"cfi":"/6/4"}`,
						PlaceLabel: "Chapter 2",
					},
					{
						Path:       "audio/talk.mp3",
						Text:       "spoken passage",
						Start:      0,
						Length:     14,
						MatchLine:  4,
						Selector:   `{"t":[12.5,25.0]}`,
						PlaceLabel: "",
					},
					{
						Path:       "notes/fallback.md",
						Text:       "single time",
						Start:      1,
						Length:     5,
						MatchLine:  0,
						Selector:   `{"t":[3.5]}`,
						PlaceLabel: "",
					},
				}, nil
			},
		}
		notes := &stubNoteLookupWithFn{
			getNotesFn: func(_ context.Context, paths []string) (map[string]domain.NoteRef, error) {
				gotNotePaths = paths
				return map[string]domain.NoteRef{
					"notes/a.md":        {Title: "Custom Title"},
					"notes/fallback.md": {Title: ""},
				}, nil
			},
		}
		uc := New(&stubFileReader{}, notes, &stubVersionLister{}, &stubTextReader{}, search)
		matches, err := uc.Search(t.Context(), Query{
			Query:  "passage",
			Limit:  5,
			Kinds:  []string{"note", "file"},
			Folder: "books",
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if gotQuery.Query != "passage" || gotQuery.Limit != 5 || gotQuery.PathPrefix != "books/" || len(gotQuery.Kinds) != 2 {
			t.Fatalf("unexpected SearchResultQuery: %+v", gotQuery)
		}
		if len(gotNotePaths) != 2 || gotNotePaths[0] != "notes/a.md" || gotNotePaths[1] != "notes/fallback.md" {
			t.Fatalf("gotNotePaths = %v", gotNotePaths)
		}
		if len(matches) != 4 {
			t.Fatalf("len(matches) = %d, want 4", len(matches))
		}
		if matches[0].Title != "Custom Title" || matches[0].File.Place != nil || matches[0].File.Line != 3 {
			t.Fatalf("matches[0] = %+v", matches[0])
		}
		if matches[1].Title != "book" || matches[1].File.Place == nil || matches[1].File.Place.CFI != "/6/4" || matches[1].File.Place.Chapter != "Chapter 2" {
			t.Fatalf("matches[1] = %+v", matches[1])
		}
		if matches[2].File.Place == nil || matches[2].File.Place.PositionSeconds == nil || *matches[2].File.Place.PositionSeconds != 12.5 ||
			matches[2].File.Place.EndSeconds == nil || *matches[2].File.Place.EndSeconds != 25.0 {
			t.Fatalf("matches[2].File.Place = %+v", matches[2].File.Place)
		}
		if matches[3].Title != "fallback" || matches[3].File.Place == nil || matches[3].File.Place.PositionSeconds == nil ||
			*matches[3].File.Place.PositionSeconds != 3.5 || matches[3].File.Place.EndSeconds != nil {
			t.Fatalf("matches[3] = %+v", matches[3])
		}
	})
}

func TestReadAdditionalEdgeCases(t *testing.T) {
	liveVersion := domain.TextVersion{Path: "books/sample.pdf", PluginID: "ocr", Key: "v1", Kind: "ocr"}
	liveID := liveVersion.GetID()
	versions := &stubVersionLister{
		listFn: func(_ context.Context, _ string) (host.TextVersionList, error) {
			return host.TextVersionList{Versions: []domain.TextVersion{liveVersion}, Live: liveID}, nil
		},
	}

	t.Run("rejects empty path and invalid read parameters", func(t *testing.T) {
		uc := New(&stubFileReader{}, &stubNoteLookup{}, &stubVersionLister{}, &stubTextReader{}, &stubTextSearch{})
		if _, err := uc.Read(t.Context(), ReadRequest{Path: "   "}); err == nil {
			t.Fatal("expected error for empty path")
		}
		if _, err := uc.Read(t.Context(), ReadRequest{Path: "notes/a.md", Page: 1, Start: 1}); err == nil {
			t.Fatal("expected error for page and start together")
		}
	})

	t.Run("plain text returns guidance on ErrNotText", func(t *testing.T) {
		files := &stubFileReader{
			readRangeFn: func(_ context.Context, _ string, _, _ int) (host.FileRange, error) {
				return host.FileRange{}, host.ErrNotText
			},
		}
		uc := New(files, &stubNoteLookup{}, &stubVersionLister{}, &stubTextReader{}, &stubTextSearch{})
		_, err := uc.Read(t.Context(), ReadRequest{Path: "books/scan.pdf"})
		if err == nil || !strings.Contains(err.Error(), "no text version") {
			t.Fatalf("got error %v, want no text version guidance", err)
		}
	})

	t.Run("readVersion rejects start past end and invalid range selector", func(t *testing.T) {
		texts := &stubTextReader{
			readTextRangeFn: func(_ context.Context, _ string, _ domain.TextVersionID, start, _ int) (host.TextRange, error) {
				return host.TextRange{Start: start, Size: 5}, nil
			},
		}
		uc := New(&stubFileReader{}, &stubNoteLookup{}, versions, texts, &stubTextSearch{})
		if _, err := uc.Read(t.Context(), ReadRequest{Path: "books/sample.pdf", Start: 10}); err == nil {
			t.Fatal("expected error for start past end")
		}

		badTexts := &stubTextReader{
			readTextRangeFn: func(_ context.Context, _ string, _ domain.TextVersionID, start, _ int) (host.TextRange, error) {
				return host.TextRange{
					Segments: []domain.TextSegment{{Text: "abc", Selector: domain.Selector("{bad")}},
					Start:    start,
					Size:     3,
				}, nil
			},
		}
		ucBad := New(&stubFileReader{}, &stubNoteLookup{}, versions, badTexts, &stubTextSearch{})
		if _, err := ucBad.Read(t.Context(), ReadRequest{Path: "books/sample.pdf"}); err == nil {
			t.Fatal("expected error for invalid selector in readVersion")
		}
	})

	t.Run("readEmptyPage propagates ReadTextRange error", func(t *testing.T) {
		errRange := errors.New("empty page range failed")
		texts := &stubTextReader{
			readTextFn: func(_ context.Context, _ string, _ domain.TextVersionID, _ string) (host.TextPage, error) {
				return host.TextPage{
					Segments: []domain.TextSegment{{Text: "", Selector: domain.Selector(`{"page":1}`)}},
				}, nil
			},
			readTextRangeFn: func(_ context.Context, _ string, _ domain.TextVersionID, _, _ int) (host.TextRange, error) {
				return host.TextRange{}, errRange
			},
		}
		uc := New(&stubFileReader{}, &stubNoteLookup{}, versions, texts, &stubTextSearch{})
		_, err := uc.Read(t.Context(), ReadRequest{Path: "books/sample.pdf", Page: 1})
		if !errors.Is(err, errRange) {
			t.Fatalf("got error %v, want wrapped %v", err, errRange)
		}
	})
}
