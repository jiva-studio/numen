package indexing_test

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/none"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vaultreading"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/embedchunks"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexing"
	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/sourcefake"
	"github.com/jiva-studio/numen/libs/core/kernel/port/noteport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
)

// notRemoving is a list of notes that takes every note but cannot take any out.
type notRemoving struct {
	noteport.NoteRepository
	err error
}

func (n notRemoving) Remove(context.Context, domain.VaultID, []string) error { return n.err }

// uncuttable is an index of sources that cannot report which are still to be
// cut, and runs a function when queried for what was cut by another recipe.
type uncuttable struct {
	indexing.SourceBacklog
	err         error
	onUnchunked func()
	onRecipe    func()
}

func (u uncuttable) GetUnchunkedSources(
	ctx context.Context, id domain.VaultID, kind domain.SourceKind, limit int,
) ([]string, error) {
	if u.onUnchunked != nil {
		u.onUnchunked()
	}
	if u.err != nil {
		return nil, u.err
	}
	return u.SourceBacklog.GetUnchunkedSources(ctx, id, kind, limit)
}

func (u uncuttable) GetSourcesWithOtherRecipe(
	ctx context.Context, id domain.VaultID, kind domain.SourceKind, recipes []string, limit int,
) ([]string, error) {
	found, err := u.SourceBacklog.GetSourcesWithOtherRecipe(ctx, id, kind, recipes, limit)
	if u.onRecipe != nil {
		u.onRecipe()
	}
	return found, err
}

// failing is a model that answers nothing, with the error it was given.
type failing struct {
	unwilling
	err error
}

func (f failing) Embed(context.Context, []string) ([][]float32, error) { return nil, f.err }

// Each pass reports its progress to the caller, and the vectors that were
// created are in the result.
func TestEachPassReportsItsProgressToTheCaller(t *testing.T) {
	isolateHome(t)
	v, readers := vaultAt(t, vaulttest.CreateVaultDir(t))
	db := openIndex(t)
	if err := db.Chunks().VectorIndex().FitVectors(t.Context(), width, pointing{}.Describe().Recipe(), "test model"); err != nil {
		t.Fatal(err)
	}
	embed := embedchunks.NewEmbed(readers, db.Chunks().Sources(), db.Chunks().Sources(), testsupport.FreeIndexClaim{}, nil, sourcefake.Wrap(pointing{}))
	making := indexing.NewReadWholeVault(
		scanner(readers, db),
		indexing.NewIndex(indexing.IndexDeps{
			Readers: readers, Sources: db.Chunks().Sources(), Records: db.Chunks().Sources(), Backlog: db.Chunks().Sources(), Lookup: db.Chunks().Sources(),
			Texts: testsupport.Texts{Readers: readers},
		}),
		embed.EmbedWithProgress,
	)
	var notes, books, made atomic.Int32

	result, err := making.Execute(t.Context(), v, indexing.ReadCallbacks{
		NotifyNotesProgress:   func(vaultreading.ScanResult) { notes.Add(1) },
		NotifyTextsProgress:   func(vaultreading.IndexResult) { books.Add(1) },
		NotifyVectorsProgress: func(vaultreading.EmbedResult) { made.Add(1) },
	})
	if err != nil {
		t.Fatal(err)
	}

	if notes.Load() == 0 {
		t.Error("the caller was not told how far the notes had got")
	}
	if books.Load() == 0 {
		t.Error("the caller was not told how far the books had got")
	}
	if made.Load() == 0 {
		t.Error("the caller was not told how far the vectors had got")
	}
	if result.Vectors.Embedded == 0 {
		t.Error("the answer holds no vectors")
	}
}

// Notes that could not all be read are an error naming the vault, carrying what
// stopped them, and the answer holds what the pass had done.
func TestNotesThatStoppedPartwayAreReportedWithWhatWasCompleted(t *testing.T) {
	isolateHome(t)
	v, readers := vaultAt(t, vaulttest.CreateVaultDir(t))
	db := openIndex(t)
	stopErr := errors.New("the notes cannot be taken out")
	notes := indexing.NewScan(readers, db.Vaults().Repository(), notRemoving{NoteRepository: db.Notes().Repository(), err: stopErr}, db.Notes().Queries(), db.Maintenance(), db.Chunks().Sources())
	notes.Walks = &db.walks
	making := indexing.NewReadWholeVault(
		notes,
		indexing.NewIndex(indexing.IndexDeps{
			Readers: readers, Sources: db.Chunks().Sources(), Records: db.Chunks().Sources(), Backlog: db.Chunks().Sources(), Lookup: db.Chunks().Sources(),
			Texts: testsupport.Texts{Readers: readers},
		}),
		embedchunks.NewEmbed(readers, db.Chunks().Sources(), db.Chunks().Sources(), testsupport.FreeIndexClaim{}, nil, none.SearchSource{}).EmbedWithProgress,
	)

	result, err := making.Execute(t.Context(), v, indexing.ReadCallbacks{})
	if !errors.Is(err, stopErr) {
		t.Fatalf("got %v", err)
	}
	if result.Notes.Notes == 0 {
		t.Error("the answer holds nothing of what the notes pass had done")
	}
}

// Books that stopped partway are an error carrying what stopped them, and the
// answer holds what the pass had done.
func TestBooksThatStoppedPartwayAreReportedWithWhatWasCompleted(t *testing.T) {
	isolateHome(t)
	v, readers := vaultAt(t, vaulttest.CreateVaultDir(t))
	db := openIndex(t)
	stopErr := errors.New("the books cannot be cut")
	making := indexing.NewReadWholeVault(
		scanner(readers, db),
		indexing.NewIndex(indexing.IndexDeps{
			Readers: readers, Sources: db.Chunks().Sources(), Records: db.Chunks().Sources(), Backlog: uncuttable{SourceBacklog: db.Chunks().Sources(), err: stopErr}, Lookup: db.Chunks().Sources(),
			Texts: testsupport.Texts{Readers: readers},
		}),
		embedchunks.NewEmbed(readers, db.Chunks().Sources(), db.Chunks().Sources(), testsupport.FreeIndexClaim{}, nil, none.SearchSource{}).EmbedWithProgress,
	)

	if _, err := scanner(readers, db).Execute(t.Context(), v); err != nil {
		t.Fatal(err)
	}
	read, err := making.IndexTexts(t.Context(), v, indexing.ReadCallbacks{})
	if !errors.Is(err, stopErr) {
		t.Fatalf("got %v", err)
	}
	if read.Seen == 0 {
		t.Error("the answer holds nothing of what the books pass had done")
	}
}

// Vectors that could not be made are an error carrying what stopped them, and
// the answer holds what the pass had done.
func TestVectorsThatStoppedAreReportedWithWhatWasCompleted(t *testing.T) {
	isolateHome(t)
	v, readers := vaultAt(t, vaulttest.CreateVaultDir(t))
	db := openIndex(t)
	if err := db.Chunks().VectorIndex().FitVectors(t.Context(), width, pointing{}.Describe().Recipe(), "test model"); err != nil {
		t.Fatal(err)
	}
	stopErr := errors.New("the model has stopped")
	embed := embedchunks.NewEmbed(readers, db.Chunks().Sources(), db.Chunks().Sources(), testsupport.FreeIndexClaim{}, nil, sourcefake.Wrap(failing{err: stopErr}))
	making := indexing.NewReadWholeVault(
		scanner(readers, db),
		indexing.NewIndex(indexing.IndexDeps{
			Readers: readers, Sources: db.Chunks().Sources(), Records: db.Chunks().Sources(), Backlog: db.Chunks().Sources(), Lookup: db.Chunks().Sources(),
			Texts: testsupport.Texts{Readers: readers},
		}),
		embed.EmbedWithProgress,
	)

	result, err := making.Execute(t.Context(), v, indexing.ReadCallbacks{})
	if !errors.Is(err, stopErr) {
		t.Fatalf("got %v", err)
	}
	if result.Vectors.Pending == 0 {
		t.Error("the answer holds nothing of what the vectors pass had done")
	}
}

// A run that ended while the books were being cut reports what had completed.
func TestReadWholeVault_ReportsCompletedTextsOnBookError(t *testing.T) {
	isolateHome(t)
	v, readers := vaultAt(t, vaulttest.CreateVaultDir(t))
	db := openIndex(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	stopErr := errors.New("the books cannot be cut")
	uncutter := uncuttable{SourceBacklog: db.Chunks().Sources(), err: stopErr, onUnchunked: cancel}
	counted := &counting{VaultReaders: readers}
	embed := embedchunks.NewEmbed(counted, db.Chunks().Sources(), db.Chunks().Sources(), testsupport.FreeIndexClaim{}, nil, sourcefake.Wrap(pointing{}))
	making := indexing.NewReadWholeVault(
		scanner(readers, db),
		indexing.NewIndex(indexing.IndexDeps{
			Readers: readers, Sources: db.Chunks().Sources(), Records: db.Chunks().Sources(), Backlog: uncutter, Lookup: db.Chunks().Sources(),
			Texts: testsupport.Texts{Readers: readers},
		}),
		embed.EmbedWithProgress,
	)

	result, err := making.Execute(ctx, v, indexing.ReadCallbacks{})
	if !errors.Is(err, stopErr) {
		t.Fatalf("got %v", err)
	}
	if result.Texts.Seen == 0 {
		t.Error("the answer holds nothing of what the books pass had done")
	}
	if counted.opened != 0 {
		t.Error("the vectors were tried on a context that had ended")
	}
}

// Books read whole are followed by the vectors, regardless of the context
// state afterwards.
func TestBooksReadWholeAreFollowedByTheVectors(t *testing.T) {
	isolateHome(t)
	v, readers := vaultAt(t, vaulttest.CreateVaultDir(t))
	db := openIndex(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	uncutter := uncuttable{SourceBacklog: db.Chunks().Sources(), onRecipe: cancel}
	books := indexing.NewIndex(indexing.IndexDeps{
		Readers: readers, Sources: db.Chunks().Sources(), Records: db.Chunks().Sources(), Backlog: uncutter, Lookup: db.Chunks().Sources(),
		Texts: testsupport.Texts{Readers: readers},
	})
	counted := &counting{VaultReaders: readers}
	embed := embedchunks.NewEmbed(counted, db.Chunks().Sources(), db.Chunks().Sources(), testsupport.FreeIndexClaim{}, nil, sourcefake.Wrap(pointing{}))
	making := indexing.NewReadWholeVault(scanner(readers, db), books, embed.EmbedWithProgress)

	_, executeErr := making.Execute(ctx, v, indexing.ReadCallbacks{})
	if !errors.Is(executeErr, context.Canceled) {
		t.Errorf("error = %v, want context.Canceled", executeErr)
	}

	if counted.opened == 0 {
		t.Error("the vectors were not tried after the books were read whole")
	}
}

// unreadable is a set of readers that open no vault, with the error they were
// given.
type unreadable struct{ err error }

func (u unreadable) Open(domain.Vault) (vaultport.VaultReader, error) { return nil, u.err }

// One source is cut again from its text, and a source that cannot be cut is an
// error naming it and carrying what stopped it.
func TestOneSourceIsSplitAgain(t *testing.T) {
	isolateHome(t)
	v, readers := vaultAt(t, vaulttest.CreateVaultDir(t))
	db := openIndex(t)
	making := newWholeVaultRead(readers, db)
	if _, err := making.Execute(t.Context(), v, indexing.ReadCallbacks{}); err != nil {
		t.Fatal(err)
	}
	if _, err := making.CutOne(t.Context(), v, "library/A Book.epub"); err != nil {
		t.Errorf("a source that can be cut failed: %v", err)
	}

	stopErr := errors.New("the vault cannot be read")
	cutting := indexing.NewReadWholeVault(
		scanner(readers, db),
		indexing.NewIndex(indexing.IndexDeps{
			Readers: unreadable{err: stopErr}, Sources: db.Chunks().Sources(), Records: db.Chunks().Sources(), Backlog: db.Chunks().Sources(), Lookup: db.Chunks().Sources(),
			Texts: testsupport.Texts{Readers: unreadable{err: stopErr}},
		}),
		embedchunks.NewEmbed(readers, db.Chunks().Sources(), db.Chunks().Sources(), testsupport.FreeIndexClaim{}, nil, none.SearchSource{}).EmbedWithProgress,
	)
	_, err := cutting.CutOne(t.Context(), v, "library/A Book.epub")
	if !errors.Is(err, stopErr) {
		t.Fatalf("got %v", err)
	}
	if !strings.Contains(err.Error(), "library/A Book.epub") {
		t.Errorf("the source is not named in %v", err)
	}
}

func isolateHome(t *testing.T) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
}
