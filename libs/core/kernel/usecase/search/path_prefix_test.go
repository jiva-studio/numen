package search_test

import (
	"context"
	"sync"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/source"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/sourcefake"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/search"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// prefixSpy records the path prefix each of the words and names searches is requested.
type prefixSpy struct {
	mu             sync.Mutex
	lexical, named []string
}

func (s *prefixSpy) FindLexical(_ context.Context, _ domain.VaultID, q source.LexicalQuery) ([]domain.SearchResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lexical = append(s.lexical, q.PathPrefix)
	return nil, nil
}

func (s *prefixSpy) GetNamedSections(_ context.Context, _ domain.VaultID, q source.LexicalQuery) ([]domain.SearchResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.named = append(s.named, q.PathPrefix)
	return nil, nil
}

func TestSearchPassesPathPrefixToEveryRanking(t *testing.T) {
	spy := &prefixSpy{}
	nearest := &nearestFake{}
	source := sourcefake.Wrap(oneWay{direction: newVector(+1)}).UseNearest(search.NewFindNearest(nearest).Execute)
	searching := search.New(spy, vaultreader.Readers{}, nil, []search.Participant{search.NewSource(source, nearest)}, search.SourceStatus{})

	p := search.Parameters{Limit: 5, PathPrefix: "library/"}
	if _, err := searching.Execute(t.Context(), domain.Vault{ID: "01VAULT"}, "heron", p); err != nil {
		t.Fatal(err)
	}
	meaning := make([]string, 0, len(nearest.coarse))
	for _, q := range nearest.coarse {
		meaning = append(meaning, q.PathPrefix)
	}
	for name, got := range map[string][]string{"words": spy.lexical, "names": spy.named, "meaning": meaning} {
		if len(got) != 1 || got[0] != "library/" {
			t.Errorf("the ranking by %s received a request for the prefix %q, want one call with library/", name, got)
		}
	}
}
