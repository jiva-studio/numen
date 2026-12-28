package note_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwriter"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/indexfile"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexing"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/search"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// changeFixture is a vault that can be both queried and written to, with the index
// kept current as a real caller would keep it.
type changeFixture struct {
	db    *index.DB
	vault domain.Vault
	index func(ctx context.Context, v domain.Vault, paths []string) error
}

func newIndexedVault(t *testing.T, notes map[string]string) (*index.DB, domain.Vault) {
	t.Helper()
	v := vaulttest.NewVault(t, notes)
	db, err := index.Open(t.Context(), indexfile.GetPath(t))
	if err != nil {
		t.Fatal(err)
	}
	testsupport.CloseAfter(t, db)

	scan := indexing.NewScan(vaultreader.Readers{}, db.Vaults().Repository(), db.Notes().Repository(), db.Notes().Queries(), db.Maintenance(), db.Chunks().Sources())
	if _, err := scan.Execute(t.Context(), v); err != nil {
		t.Fatal(err)
	}
	return db, v
}

func openChangeFixture(t *testing.T, notes map[string]string) changeFixture {
	t.Helper()
	db, v := newIndexedVault(t, notes)
	refresh := indexing.NewRefreshFrom(indexing.RefreshDeps{
		Readers: vaultreader.Readers{}, Vaults: db.Vaults().Repository(), Notes: db.Notes().Repository(),
		Queries: db.Chunks().Sources(), Sources: db.Chunks().Sources(), Now: testsupport.NewClock(),
		Ledger: indexing.NewLedger(),
	})

	return changeFixture{
		db:    db,
		vault: v,
		index: func(ctx context.Context, v domain.Vault, paths []string) error {
			_, err := refresh.Execute(ctx, v, paths)
			return err
		},
	}
}

func (c changeFixture) search() search.Search {
	return search.New(c.db.Chunks().Search(), vaultreader.Readers{}, nil, nil, search.SourceStatus{})
}

func (c changeFixture) create() note.Create {
	return note.NewCreate(vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}, c.db.Notes().Queries(), c.index, testsupport.NewClock(), testsupport.NewEntropy(), nil)
}

func (c changeFixture) moveDeps() note.MoveDeps {
	return note.MoveDeps{
		Readers: vaultreader.Readers{}, Writers: vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()},
		Links: c.db.Notes().Queries(), Names: c.db.Notes().Queries(), Sources: c.db.Chunks().Sources(), Index: c.index, Now: testsupport.NewClock(), Entropy: testsupport.NewEntropy(),
	}
}

func (c changeFixture) move() note.Move { return note.NewMove(c.moveDeps()) }

func (c changeFixture) remove() note.Remove {
	return note.NewRemove(
		vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}, c.db.Notes().Queries(), c.db.Chunks().Sources(), c.db.Chunks().Sources(), c.index,
		nil,
	)
}

func (c changeFixture) newEditLinks() note.EditLinks {
	return note.NewEditLinks(
		vaultreader.Readers{}, vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}, c.index, testsupport.NewClock(), testsupport.NewEntropy())
}

func (c changeFixture) listLinks(t *testing.T, path string) []domain.ResolvedLink {
	t.Helper()
	found, err := c.db.Notes().Queries().ListLinks(t.Context(), c.vault.ID, path)
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func (c changeFixture) read(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(c.vault.Path, filepath.FromSlash(path)))
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(raw)
}
