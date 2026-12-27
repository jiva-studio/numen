package indexfile

import (
	"context"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// Open opens a migrated index of the test's own that holds the vaults given, and closes it when the
// test ends.
func Open(tb testing.TB, vaults ...domain.Vault) *index.DB {
	tb.Helper()
	db, err := index.Open(tb.Context(), GetPath(tb), index.DisableSync())
	if err != nil {
		tb.Fatal(err)
	}
	testsupport.CloseAfter(tb, db)
	for _, v := range vaults {
		if err := db.Vaults().Repository().Register(tb.Context(), v.ID); err != nil {
			tb.Fatal(err)
		}
	}
	return db
}

// ListSmallChunks returns the small chunks the index holds of a vault: the ones that lack a vector
// under a recipe no model has.
func ListSmallChunks(ctx context.Context, tb testing.TB, db *index.DB, v domain.Vault) []domain.SearchResult {
	tb.Helper()
	const all = 100_000
	found, _, err := db.Chunks().Sources().GetUnembeddedChunks(ctx, v.ID, "no model", "", all)
	if err != nil {
		tb.Fatal(err)
	}
	return found
}
