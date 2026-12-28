package container_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/container"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/chunking"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchsource"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/indexfile"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/sourcefake"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// A note is split at the sizes the settings define. The chunks a vault needs
// vectors for are its small ones, and each is under the input limit of the
// model that will embed it.
func TestANoteIsSplitAtTheSettingsSizes(t *testing.T) {
	t.Parallel()
	db, err := container.OpenIndex(container.Config{
		Paths: container.Paths{IndexPath: indexfile.GetPath(t)},
	}, container.NewResources(), t.Context())
	if err != nil {
		t.Fatal(err)
	}
	testsupport.CloseAfter(t, db)

	const maxTokens = 8
	target := container.NewTestInstallation(container.Config{Paths: container.Paths{ServiceDir: ".numen"}}, nil)
	container.GetChunkTokens(target.Resources).Set(maxTokens)
	v := domain.Vault{ID: "v", Path: t.TempDir()}

	_, err = container.ReadWholeVault(target, t.Context(), db, sourcefake.Wrap(wide{384}), v)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Vaults().Repository().Register(t.Context(), v.ID); err != nil {
		t.Fatal(err)
	}

	body := strings.TrimSpace(strings.Repeat("chunks carry vectors ", 100))
	n := domain.Note{
		FileStat: domain.FileStat{Path: "notes/cut.md", Size: int64(len(body)), ModTime: time.Unix(0, 1)},
		Title:    "Cut",
		Body:     body,
	}
	if err := db.Notes().Repository().Save(t.Context(), v.ID, target.CutNotes().Execute([]domain.Note{n})); err != nil {
		t.Fatal(err)
	}

	unembedded, _, err := db.Chunks().Sources().GetUnembeddedChunks(t.Context(), v.ID, wide{384}.Describe().Recipe(), "", 1000)
	if err != nil {
		t.Fatal(err)
	}
	if len(unembedded) == 0 {
		t.Fatal("a note of a hundred lines needs no vector")
	}
	limit := chunking.GetCharacterBound(maxTokens)
	for _, p := range unembedded {
		if p.Length > limit {
			t.Errorf("a chunk of %d characters is embedded by a model that reads %d", p.Length, limit)
		}
	}
}

// The vector index is built for one width, and the width is the model's.
// Whichever entry point makes a vault searchable settles it.
func TestMakingAVaultSearchableFitsTheVectorIndex(t *testing.T) {
	t.Parallel()
	db, err := container.OpenIndex(container.Config{
		Paths: container.Paths{IndexPath: indexfile.GetPath(t)},
	}, container.NewResources(), t.Context())
	if err != nil {
		t.Fatal(err)
	}
	testsupport.CloseAfter(t, db)

	target := container.NewTestInstallation(container.Config{Paths: container.Paths{ServiceDir: ".numen"}}, nil)
	v := domain.Vault{ID: "v", Path: t.TempDir()}

	if _, err := container.ReadWholeVault(target, t.Context(), db, sourcefake.Wrap(wide{384}), v); err != nil {
		t.Fatal(err)
	}
	// A source of no width has not described itself: the vault is read, the index is not fitted to it,
	// and the index refuses that width.
	if _, err := container.ReadWholeVault(target, t.Context(), db, sourcefake.Wrap(wide{0}), v); err != nil {
		t.Fatalf("a source that has not described itself gave %v", err)
	}
	if err := db.Chunks().VectorIndex().FitVectors(t.Context(), 0, wide{0}.Describe().Recipe(), "test model"); err == nil || !strings.Contains(err.Error(), "not a vector") {
		t.Fatalf("the index fitted to no width gave %v", err)
	}
}

// wide is a model of the width given.
type wide struct{ dimensions int }

func (w wide) Describe() searchsource.Description {
	return searchsource.Description{Name: "wide", Width: w.dimensions, SourceRecipe: "mean"}
}

func (wide) Embed(context.Context, []string) ([][]float32, error) { return nil, nil }

func (wide) Close() error { return nil }
