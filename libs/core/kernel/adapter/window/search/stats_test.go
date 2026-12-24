package search

import (
	"context"
	"testing"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/index"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchsource"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/search"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/searchcancel"
)

// indexRows is what the index holds, by vault, and the vaults and recipes it was asked for.
type indexRows struct {
	counts map[domain.VaultID]index.Counts
	sizes  index.Sizes
	asked  []string
}

func (r *indexRows) GetIndexCounts(_ context.Context, vaultID domain.VaultID, recipe string) (index.Counts, error) {
	r.asked = append(r.asked, string(vaultID)+" "+recipe)
	return r.counts[vaultID], nil
}

func (r *indexRows) GetIndexSizes(context.Context) (index.Sizes, error) {
	return r.sizes, nil
}

type describedSource searchsource.Description

func (s describedSource) Describe() searchsource.Description { return searchsource.Description(s) }

func newStatsHandler(vault domain.Vault, rows *indexRows, source Source) *Handler {
	return NewHandler(
		shownVault{v: vault},
		search.NewFindNames(names{}, tabKinds{}, nil),
		search.NewFindText(search.Search{}, titles{}, types{}, tabKinds{}),
		searchcancel.NewSearches(testsupport.NewClock()),
		IndexStats{Stats: search.NewStats(rows, testsupport.NewClock()), Source: source},
	)
}

func TestGetIndexStatsReturnsTheCountsOfTheShownVault(t *testing.T) {
	rows := &indexRows{
		counts: map[domain.VaultID]index.Counts{
			"v1": {Chunks: 12, Vectors: 9, Sources: 3, Extensions: []index.ExtensionCount{
				{Extension: "md", Sources: 2, Chunks: 7}, {Extension: "pdf", Sources: 1, Chunks: 5},
			}},
			"v2": {Chunks: 40, Vectors: 40, Sources: 8},
		},
		sizes: index.Sizes{Database: 4096, Vectors: 2048},
	}
	model := searchsource.Description{Name: "bge-m3", SourceRecipe: "local|bge-m3", Width: 1024}
	handler := newStatsHandler(domain.Vault{ID: "v1"}, rows, describedSource(model))

	answer, err := handler.GetIndexStats(t.Context(), connect.NewRequest(&v1.GetIndexStatsRequest{}))

	if err != nil {
		t.Fatal(err)
	}
	got := answer.Msg
	if got.GetError() != v1.ErrorCode_ERROR_CODE_UNSPECIFIED || got.GetRecipe() != model.Recipe() || got.GetModel() != "bge-m3" ||
		got.GetDimensions() != 1024 || got.GetChunkCount() != 12 || got.GetVectorCount() != 9 || got.GetSourceCount() != 3 ||
		got.GetDatabaseBytes() != 4096 || got.GetVectorBytes() != 2048 {
		t.Errorf("answered %v", got)
	}
	extensions := got.GetExtensions()
	if len(extensions) != 2 || extensions[0].GetExtension() != "md" || extensions[0].GetSourceCount() != 2 ||
		extensions[0].GetChunkCount() != 7 || extensions[1].GetExtension() != "pdf" {
		t.Errorf("answered extensions %v", extensions)
	}
	if want := "v1 " + model.Recipe(); len(rows.asked) != 1 || rows.asked[0] != want {
		t.Errorf("the index was asked for %v, want [%s]", rows.asked, want)
	}
}

func TestGetIndexStatsAnswersNoModelWithoutASearchSource(t *testing.T) {
	for name, source := range map[string]Source{
		"no source":          nil,
		"undescribed source": describedSource(searchsource.Description{}),
	} {
		t.Run(name, func(t *testing.T) {
			rows := &indexRows{}
			handler := newStatsHandler(domain.Vault{ID: "v1"}, rows, source)

			answer, err := handler.GetIndexStats(t.Context(), connect.NewRequest(&v1.GetIndexStatsRequest{}))

			if err != nil || answer.Msg.GetError() != v1.ErrorCode_ERROR_CODE_NO_SEARCH_SOURCE || len(rows.asked) != 0 {
				t.Errorf("answered %v (%v) after asking the index %v", answer.Msg, err, rows.asked)
			}
		})
	}
}

func TestGetIndexStatsAnswersNoVaultInAWindowShowingNone(t *testing.T) {
	rows := &indexRows{}
	model := searchsource.Description{Name: "bge-m3", SourceRecipe: "local|bge-m3", Width: 1024}
	handler := newStatsHandler(domain.Vault{}, rows, describedSource(model))

	answer, err := handler.GetIndexStats(t.Context(), connect.NewRequest(&v1.GetIndexStatsRequest{}))

	if err != nil || answer.Msg.GetError() != v1.ErrorCode_ERROR_CODE_NO_VAULT || len(rows.asked) != 0 {
		t.Errorf("answered %v (%v) after asking the index %v", answer.Msg, err, rows.asked)
	}
}
