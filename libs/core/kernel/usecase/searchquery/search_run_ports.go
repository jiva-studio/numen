package searchquery

import (
	"context"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchquery"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchrun"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// IndexGenerations gives the generation of the index of a vault: a text that changes whenever indexing
// changes the index of the vault, and differs between two starts of the core.
type IndexGenerations interface {
	GetGeneration(v domain.VaultID) string
}

// RunQuery runs a query of the language over a vault.
type RunQuery func(ctx context.Context, v domain.Vault, r searchquery.Request) (searchquery.SearchResults, error)

// QueryCheck reports the problems of the query language without executing a search.
type QueryCheck interface {
	Execute(ctx context.Context, query string) ([]searchrun.Problem, error)
}

// PluginNames returns the manifest name of a plugin, which its search tasks show.
type PluginNames func(pluginID string) string
