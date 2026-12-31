package refresh

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/domain/resultcache"
	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/searchnote"
)

// State is a saved search as the view reads it: the note as it is now, the problems of the note or of
// its last run counted from the first line of the query, its cache, and whether a run will replace the cache or is on its way.
type State struct {
	Definition searchnote.Definition
	Problems   []resultcache.Problem
	Record     resultcache.Record
	HasRecord  bool
	IsStale    bool
	IsRunning  bool
}

// viewWatch adds the watches of a note and reports whether a run of it is on its way.
type viewWatch interface {
	add(key watchKey, onLast func()) (<-chan Change, func())
	isRunning(key watchKey) bool
}

// viewEdit finds and cancels the run the latest edit of a note started.
type viewEdit interface {
	getRunID(key watchKey) int
	cancelRun(key watchKey, id int)
}

// View reads the state of a saved search and watches its runs, for the tab of its note.
type View struct {
	open    func(id domain.VaultID) Vault
	watches viewWatch
	edits   viewEdit
}

// ReadState reads the note and its cache without a run. A note of another type returns
// searchnote.ErrNotASearch.
func (v *View) ReadState(ctx context.Context, vault domain.VaultID, notePath string) (State, error) {
	opened := v.open(vault)
	raw, stat, err := opened.Notes.Read(ctx, notePath)
	if err != nil {
		return State{}, err
	}
	if !searchnote.IsSearch(stat, raw) {
		return State{}, searchnote.ErrNotASearch
	}
	want := readTarget(stat, raw)
	record, hasRecord, err := readRecord(ctx, opened, resultcache.GetFileName(want.definition.ID, notePath))
	if err != nil {
		return State{}, err
	}
	problems := want.problems
	// gomutants:disable-next-line EXPRESSION_REMOVE reason="a missing record has no errors and its empty hash differs from every query hash"
	if len(problems) == 0 && hasRecord && !isChanged(want, record) {
		problems = record.Errors
	}
	return State{
		Definition: want.definition, Problems: problems, Record: record, HasRecord: hasRecord,
		// gomutants:disable-next-line EXPRESSION_REMOVE reason="a missing record has an empty hash and every query has a hash"
		IsStale:   !hasRecord || record.StaleSince != nil || isChanged(want, record),
		IsRunning: v.IsRunning(vault, notePath),
	}, nil
}

// Watch returns a channel that receives each start of a run of the note and each write of its cache, and
// the function that ends the watch and closes the channel. The end of the last watch of the note cancels
// the run its latest edit started.
func (v *View) Watch(vault domain.VaultID, notePath string) (<-chan Change, func()) {
	key := watchKey{vault: vault, path: notePath}
	runID := 0
	changes, stop := v.watches.add(key, func() { runID = v.edits.getRunID(key) })
	return changes, func() {
		stop()
		v.edits.cancelRun(key, runID)
	}
}

// IsRunning reports whether a run of the note is on its way.
func (v *View) IsRunning(vault domain.VaultID, notePath string) bool {
	return v.watches.isRunning(watchKey{vault: vault, path: notePath})
}
