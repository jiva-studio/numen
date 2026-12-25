package search

import (
	"context"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/search"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/searchcancel"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

// candidateLimits records how many candidates a search asks of the words, the section names and a source.
type candidateLimits struct{ words, names, source int }

func (l *candidateLimits) FindLexical(_ context.Context, _ domain.VaultID, q source.LexicalQuery) ([]domain.SearchResult, error) {
	l.words = q.Limit
	return nil, nil
}

func (l *candidateLimits) GetNamedSections(_ context.Context, _ domain.VaultID, q source.LexicalQuery) ([]domain.SearchResult, error) {
	l.names = q.Limit
	return nil, nil
}

func (l *candidateLimits) Rank(_ context.Context, _ domain.Vault, q search.Query) (search.ParticipantResults, error) {
	l.source = q.Limit
	return search.ParticipantResults{}, nil
}

func TestTextSearchAsksForCandidatesOfTheLargestWindowLimit(t *testing.T) {
	scopes := map[string]*v1.SearchTextRequest{
		"vault": {},
		"collection": {
			Kinds:            []string{string(domain.KindPlugin)},
			CollectionFilter: &v1.CollectionFilter{PluginId: "example", Collection: "records"},
		},
	}
	for name, request := range scopes {
		t.Run(name, func(t *testing.T) {
			ask := func(limit int32) candidateLimits {
				asked := &candidateLimits{}
				handler := NewHandler(
					shownVault{v: domain.Vault{ID: "v1", Name: "Garden"}},
					search.NewFindNames(names{}, tabKinds{}, nil),
					search.NewFindText(search.New(asked, nil, nil, []search.Participant{asked}, search.SourceStatus{}), titles{}, types{}, tabKinds{}),
					searchcancel.NewSearches(testsupport.NewClock()),
					IndexStats{Stats: nil, Source: nil},
				)
				request.Query, request.Mode, request.Limit = "heron", v1.SearchMode_SEARCH_MODE_HYBRID, limit
				if _, err := handler.SearchText(t.Context(), connect.NewRequest(request)); err != nil {
					t.Fatal(err)
				}
				return *asked
			}
			most := ask(200)
			if most.words == 0 || most.names == 0 || most.source == 0 {
				t.Fatalf("a limit of 200 asked for %+v, want candidates of every participant", most)
			}
			if got := ask(1000); got != most {
				t.Errorf("a limit of 1000 asked for %+v, want %+v as for 200", got, most)
			}
		})
	}
}
