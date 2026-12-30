package vaultnames_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/vaultnames"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

type notesStub struct {
	ports.Notes
	removed []string
}

func (n *notesStub) RemoveNotes(_ context.Context, paths []string) ([]host.NoteRemoval, error) {
	n.removed = paths
	removals := make([]host.NoteRemoval, len(paths))
	for i, path := range paths {
		removals[i] = host.NoteRemoval{Path: path}
	}
	return removals, nil
}

func TestNotes_RemovesANoteOfADecomposedNameByItsComposedName(t *testing.T) {
	feed := createPagedFeed(t, newDiskStub(nil), createLoad(createChange(host.EventFileAdded, 1, 1, decomposed))...)
	stub := &notesStub{}
	notes := vaultnames.New().GetNotes(vaultID, feed, stub)

	removals, err := notes.RemoveNotes(t.Context(), []string{plain, composed})

	if err != nil {
		t.Fatal(err)
	}
	if want := []string{plain, decomposed}; !slices.Equal(stub.removed, want) {
		t.Errorf("the host removed %q, want %q", stub.removed, want)
	}
	if len(removals) != 2 || removals[0].Path != plain || removals[1].Path != composed {
		t.Errorf("removals = %+v, want those of %q and %q", removals, plain, composed)
	}
}

type absentStub struct {
	ports.Absent
	path, hash  string
	completedAt time.Time
}

func (a *absentStub) EvictFile(_ context.Context, path, expectedHash string) error {
	if path != a.path {
		return host.ErrNotExist
	}
	a.path, a.hash = "", expectedHash
	return nil
}

func TestAbsent_EvictsAFileOfADecomposedNameByItsComposedName(t *testing.T) {
	feed := createPagedFeed(t, newDiskStub(nil), createLoad(createChange(host.EventFileAdded, 1, 1, decomposed))...)
	stub := &absentStub{path: decomposed}
	absent := vaultnames.New().GetAbsent(vaultID, feed, stub)

	if err := absent.EvictFile(t.Context(), composed, "hash of the note"); err != nil {
		t.Fatal(err)
	}

	if stub.path != "" || stub.hash != "hash of the note" {
		t.Errorf("the host holds %q and was given the hash %q, want the file evicted by its hash", stub.path, stub.hash)
	}
}

func (a *absentStub) CompleteAbsentFiles(_ context.Context, at time.Time) error {
	a.completedAt = at
	return nil
}

func TestAbsent_StatesTheTimeOfACompleteListToTheHost(t *testing.T) {
	stub, at := &absentStub{}, time.Date(2026, time.March, 15, 10, 0, 0, 0, time.UTC)
	absent := vaultnames.New().GetAbsent(vaultID, createPagedFeed(t, newDiskStub(nil)), stub)

	if err := absent.CompleteAbsentFiles(t.Context(), at); err != nil {
		t.Fatal(err)
	}

	if !stub.completedAt.Equal(at) {
		t.Errorf("the host was given %v, want %v", stub.completedAt, at)
	}
}
