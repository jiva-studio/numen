package hostsearch

import (
	"context"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/search"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

type unavailableCollection struct {
	err error
}

func (r unavailableCollection) GetOwner() (string, error) {
	return "", r.err
}

func (r unavailableCollection) Read(context.Context, plugin.CollectionScope, []plugin.CollectionHit) ([]plugin.CollectionText, error) {
	panic("an unavailable collection cannot be read")
}

func TestUnavailableCollectionContributesNoResults(t *testing.T) {
	for _, reason := range []error{plugin.ErrPermissionDenied, plugin.ErrNoSearchSource} {
		ranker := CollectionRanker{Reader: unavailableCollection{err: reason}}
		results, err := ranker.RankCollection(t.Context(), domain.Vault{ID: "vault"}, "wolves", search.Parameters{Lexical: 10})
		if err != nil || len(results) != 0 {
			t.Fatalf("unavailable collection: %v, %v", results, err)
		}
	}
}
