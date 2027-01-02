// Package refresh keeps the results of the saved searches of a vault up to date: it marks them stale when
// the index changes, runs the ones that are due one after another on the search of the core, and writes
// each result into the cache file of its note.
//
// The runs of one vault go one after another, an interactive run before the searches of a batch that
// wait; the runs of two vaults go on together. A run whose note or query has problems, or that fails,
// keeps the last good results and records the time and the reason, stale, so it is tried again after the
// cooldown; a failure of the host returns its error. A run the core reports stale stays stale.
package refresh

import (
	"context"
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/ports"
)

// Settings are the cooldown between two runs of one search, in minutes.
type Settings struct {
	RefreshMinutes int
}

// Change is what a watch of a note receives: the start of a run, and the write of its cache with the
// time of the last good run.
type Change struct {
	ComputedAt time.Time
	IsRunning  bool
}

// Vault is what a run reads and writes of one vault.
type Vault struct {
	Feed                 host.FileChangeLister
	IndexStates          ports.IndexStates
	GetEmbeddingState    func(context.Context) (host.EmbeddingState, error)
	GetRerankingRevision func(context.Context) (string, error)
	Notes                ports.Notes
	Lookup               ports.NoteLookup
	Search               ports.Search
	Store                ports.Store
	Records              ports.Records
}

// Dependencies are the vaults the runs open, the task list of the host, the log of the runs in the
// background and the timer that wakes a batch when a cooldown ends.
type Dependencies struct {
	Open  func(id domain.VaultID) Vault
	Tasks ports.Tasks
	Log   ports.Log
	Timer ports.Timer
}

// New returns the batch, the interactive runs and the view of the saved searches of the vaults of one
// process over the dependencies, with the settings at the time of each run. The three share the order of
// the runs of each vault and the watches of the notes.
func New(dependencies Dependencies, settings func() Settings, clock ports.Clock) (*Batch, *Interactive, *View) {
	locks, watches, edits, started := newVaultLocks(), newWatchers(), newEdits(), &sync.WaitGroup{}
	records := &recordLock{Mutex: sync.Mutex{}, generations: map[domain.VaultID]uint64{}}
	tasks := &refreshTasks{mu: sync.Mutex{}, host: dependencies.Tasks, vaults: make(map[domain.VaultID]*refreshTask)}
	runs := &runner{log: dependencies.Log, clock: clock, records: records, watches: watches, tasks: tasks}
	batch := &Batch{
		open: dependencies.Open, tasks: tasks, log: dependencies.Log, getSettings: settings, clock: clock,
		started: started, locks: locks, watches: watches, timers: newTimers(dependencies.Timer), runs: runs,
		stop: &stopSignal{ch: make(chan struct{}), once: sync.Once{}},
	}
	interactive := &Interactive{
		open: dependencies.Open, log: dependencies.Log, getSettings: settings, clock: clock, started: started,
		locks: locks, watches: watches, edits: edits, runs: runs,
	}
	return batch, interactive, &View{open: dependencies.Open, watches: watches, edits: edits}
}

func getNow(clock ports.Clock) time.Time {
	return clock.Now().UTC().Truncate(time.Second)
}
