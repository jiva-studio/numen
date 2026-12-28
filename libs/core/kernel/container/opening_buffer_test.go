package container

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/vaultwiring"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/indexfile"
	"github.com/jiva-studio/numen/libs/core/kernel/port/noteport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexing"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// repositoryAnswering is a note repository whose writes all answer err.
type repositoryAnswering struct {
	noteport.NoteRepository
	err error
}

func (r repositoryAnswering) Save(context.Context, domain.VaultID, []domain.NoteChunks) error {
	return r.err
}

func (r repositoryAnswering) Remove(context.Context, domain.VaultID, []string) error {
	return r.err
}

// What is written under a walk and then fails to be read again is reported to
// the handler, and a walk with nothing written under it reports nothing.
func TestARefreshAfterTheWalkReportsItsFailure(t *testing.T) {
	t.Parallel()
	for _, one := range []struct {
		what    string
		encoded bool
		reports int
	}{
		{"nothing written under the walk", false, 0},
		{"a note written under the walk", true, 1},
	} {
		cfg := NewTestInstallation(Config{Paths: Paths{IndexPath: indexfile.GetPath(t)}}, nil)
		db, err := vaultwiring.OpenIndex(cfg.buildVaultWiring(), t.Context())
		if err != nil {
			t.Fatal(err)
		}
		testsupport.CloseAfter(t, db)
		v := vaulttest.NewVault(t, map[string]string{"Leaf.md": "---\ntitle: Leaf\n---\n\n# Leaf\n"})

		opening := vaultwiring.CreateVaultOpener(cfg.buildVaultWiring(), db)
		broken := errors.New("index unavailable")
		opening.Refresh = indexing.NewRefreshFrom(indexing.RefreshDeps{
			Readers: cfg.buildVaultWiring().Readers, Vaults: db.Vaults().Repository(), Notes: repositoryAnswering{err: broken},
			Queries: db.Chunks().Sources(), Sources: db.Chunks().Sources(), Now: GetClock(cfg.Resources),
			Ledger: indexing.NewLedger(),
		})

		var received []error
		open := opening.Begin(t.Context(), v, nil, func(err error) { received = append(received, err) })

		got, err := open.Read(t.Context(), func() {
			if one.encoded {
				recorder, isRecorder := opening.Buffered.(interface{ Record(path string) })
				if !isRecorder {
					t.Fatal("the buffered writes cannot record a path")
				}
				recorder.Record("Leaf.md")
			}
		})
		if err != nil {
			t.Fatalf("%s: %v", one.what, err)
		}
		if got.Notes != 1 {
			t.Errorf("%s: the walk read %d notes", one.what, got.Notes)
		}
		if len(received) != one.reports {
			t.Errorf("%s: %d failures reported, want %d: %v", one.what, len(received), one.reports, received)
		}
		for _, err := range received {
			if !errors.Is(err, broken) {
				t.Errorf("%s: reported %v", one.what, err)
			}
		}
	}
}

// The notes indexed while their modification time is recent are remembered in
// one ledger by every refresh of the index.
func TestEveryRefreshOfAnIndexSharesItsLedger(t *testing.T) {
	t.Parallel()
	cfg := NewTestInstallation(Config{Paths: Paths{IndexPath: indexfile.GetPath(t)}}, nil)
	db, err := vaultwiring.OpenIndex(cfg.buildVaultWiring(), t.Context())
	if err != nil {
		t.Fatal(err)
	}
	testsupport.CloseAfter(t, db)
	v := vaulttest.NewVault(t, map[string]string{
		"One.md": "---\ntitle: One\n---\n\n# One\n",
		"Two.md": "---\ntitle: Two\n---\n\n# Two\n",
	})

	if _, err := vaultwiring.CreateVaultOpener(cfg.buildVaultWiring(), db).GetRefresh().Execute(t.Context(), v, []string{"One.md"}); err != nil {
		t.Fatal(err)
	}
	if got := db.Ledger.Len(); got != 1 {
		t.Fatalf("the opener's refresh left %d notes in the index's ledger", got)
	}
	if err := UpdateIndex(cfg, db)(t.Context(), v, []string{"Two.md"}); err != nil {
		t.Fatal(err)
	}
	if got := db.Ledger.Len(); got != 2 {
		t.Errorf("the update left %d notes in the index's ledger", got)
	}
}
