package indexing

import (
	"context"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/connection"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vaultreading"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/work"
	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/port/searchsourceport"
)

const taskIndexingTexts = "Indexing file texts"

// QuietPeriod is how long the vault has to have been still before the notes
// written into it are embedded.
const QuietPeriod = 8 * time.Second

// shortestPause is the least a refusal of the search source holds indexing for, so a source that names a time
// already passed is not asked again at once.
const shortestPause = time.Minute

// longestPause is the most a refusal of the search source holds indexing for before one new try, whatever time the
// source names: the refusal ends early when the account gets a larger plan. The connection of the source may be set
// aside for connection.MaxCooldown when the plan changes, so the try after that still comes within the hour.
const longestPause = time.Hour - connection.MaxCooldown

// Events receives the progress and results of indexing a vault.
type Events interface {
	// ReportTask puts one piece of work in the list of what is being done, and
	// FinishTask takes it out.
	ReportTask(offset work.Task)
	FinishTask(id string)
	// ReportError reports why a pass could not run.
	ReportError(err error)
	// ReportNotes reports that the notes of a vault were read.
	ReportNotes(v domain.Vault, notes int)
	// ReportTexts reports how many file texts were cut.
	ReportTexts(v domain.Vault, res vaultreading.IndexResult)
}

// ReadWholeVaultOpener is the three passes over a vault, for the search source given. The worker fits the
// vector index to the source of the passes it opens.
type ReadWholeVaultOpener func(
	ctx context.Context, source searchsourceport.Source, v domain.Vault, rebuild bool,
) (ReadWholeVault, error)

// ReadNotes is the first walk over a vault. It answers what the walk did.
type ReadNotes func(ctx context.Context, during func()) (vaultreading.ScanResult, error)

// GetVectorCounts answers how many chunks the vault holds that can carry a vector, and how
// many carry one.
type GetVectorCounts func(ctx context.Context, v domain.Vault) (EmbeddingProgress, error)

// IndexChangeHandler is notified after a pass changed the index of a vault and left nothing pending. A pass that
// changes nothing notifies nothing.
type IndexChangeHandler func(ctx context.Context, v domain.Vault)

// Config is what a worker is made from.
type Config struct {
	Reading               ReadWholeVaultOpener
	Source                searchsourceport.Source
	VectorCounts          GetVectorCounts
	HasPendingCollections func(context.Context, domain.VaultID, string) (bool, error)
	IndexChanged          IndexChangeHandler
	Events                Events
	Quiet                 time.Duration
	CreateTimer           func(time.Duration) <-chan time.Time
	Now                   func() time.Time
	VectorSkips           SkippedVectors
	TextSkips             SkippedTexts
}

// Worker keeps the index of a vault in sync with its content, one pass at a
// time, and never while another pass is running.
// After the first pass, work arrives as a file with text, found and cut before
// anything is embedded; a note, which arrives already cut and needs only its
// vectors; and a file a plugin extended with more text. A search source that has not described itself is
// not indexed for yet: the change of its description starts the pass that indexes for it. A search source
// that refuses to index until a time is not asked again before that time, and the pass then resumes by itself.
type Worker struct {
	reading               ReadWholeVaultOpener
	source                searchsourceport.Source
	vectorCounts          GetVectorCounts
	hasPendingCollections func(context.Context, domain.VaultID, string) (bool, error)
	indexChanged          IndexChangeHandler
	events                Events
	debounce              time.Duration
	createTimer           func(time.Duration) <-chan time.Time
	now                   func() time.Time
	wakes                 atomic.Pointer[channelWakes]
	vectorSkips           SkippedVectors
	textSkips             SkippedTexts
}

func NewWorker(cfg Config) *Worker {
	worker := &Worker{
		reading:               cfg.Reading,
		source:                cfg.Source,
		vectorCounts:          cfg.VectorCounts,
		hasPendingCollections: cfg.HasPendingCollections,
		indexChanged:          cfg.IndexChanged,
		events:                cfg.Events,
		debounce:              cfg.Quiet,
		createTimer:           cfg.CreateTimer,
		now:                   cfg.Now,
		vectorSkips:           cfg.VectorSkips,
		textSkips:             cfg.TextSkips,
	}
	worker.wakes.Store(newChannelWakes())
	return worker
}

// WakeSources leaves one pass over the file texts waiting.
func (w *Worker) WakeSources() { w.wakes.Load().wakeSources() }

// WakeNotes leaves one pass over the notes' vectors waiting. Several changes at
// once are one pass.
func (w *Worker) WakeNotes() { w.wakes.Load().wakeNotes() }

// ClearSkips indexes again the sources at the paths given whose indexing a
// person canceled. The vault calls it for every path it reports changed.
func (w *Worker) ClearSkips(paths []string) {
	w.vectorSkips.Clear(paths)
	w.textSkips.Clear(paths)
}

func (w *Worker) openReading(
	ctx context.Context, v domain.Vault, rebuild bool,
) (ReadWholeVault, error) {
	making, err := w.reading(ctx, w.source, v, rebuild)
	if err != nil {
		return ReadWholeVault{}, err
	}
	if err := making.Fit(ctx); err != nil {
		return ReadWholeVault{}, err
	}
	return making, nil
}

func (w *Worker) waitUntil(at time.Time) <-chan time.Time {
	return w.createTimer(min(max(at.Sub(w.now()), shortestPause), longestPause))
}

func (w *Worker) waitForQuiet() <-chan time.Time { return w.createTimer(w.debounce) }

func (w *Worker) wakeRead() { w.wakes.Load().wakeRead() }

func (w *Worker) notifyIndexChanged(ctx context.Context, v domain.Vault) {
	if w.indexChanged == nil || ctx.Err() != nil {
		return
	}
	w.indexChanged(ctx, v)
}

func (w *Worker) newPass(s *Session, rebuild bool) *pass {
	return &pass{
		env: w, events: w.events, waits: s.signals, vectorSkips: w.vectorSkips, textSkips: w.textSkips,
		drainSources: s.drain, v: s.vault, isRebuild: rebuild,
	}
}

// wakeWaits waits for the signals that something arrived for a pass to do.
type wakeWaits interface {
	getSourcesWake() <-chan struct{}
	getNotesWake() <-chan struct{}
	readWakeChannel() <-chan struct{}
	// stopOnWake returns a context that ends when any of the signals arrives, and leaves that signal held.
	stopOnWake(ctx context.Context) (context.Context, func())
	// hasWakes reports whether a signal is held and not taken.
	hasWakes() bool
}

// channelWakes are the signals that something arrived for a pass to do. Each is held until a pass takes it,
// and several of the same kind are one.
type channelWakes struct {
	vault   domain.VaultID
	sources chan struct{}
	notes   chan struct{}
	read    chan struct{}
}

func newChannelWakes() *channelWakes {
	return &channelWakes{sources: make(chan struct{}, 1), notes: make(chan struct{}, 1), read: make(chan struct{}, 1)}
}

func (c *channelWakes) getVaultWakes(id domain.VaultID) *channelWakes {
	next := *c
	if c.vault != "" && c.vault != id {
		next.notes = make(chan struct{}, 1)
	}
	next.vault = id
	return &next
}

func (c *channelWakes) wakeSources() { signal(c.sources) }

func (c *channelWakes) wakeNotes() { signal(c.notes) }

func (c *channelWakes) wakeRead() { signal(c.read) }

func (c *channelWakes) getSourcesWake() <-chan struct{} { return c.sources }

func (c *channelWakes) getNotesWake() <-chan struct{} { return c.notes }

func (c *channelWakes) readWakeChannel() <-chan struct{} { return c.read }

func (c *channelWakes) hasWakes() bool {
	return len(c.sources) > 0 || len(c.notes) > 0 || len(c.read) > 0
}

func (c *channelWakes) stopOnWake(ctx context.Context) (context.Context, func()) {
	underCtx, end := context.WithCancel(ctx)
	var watchers sync.WaitGroup
	for _, wake := range []chan struct{}{c.read, c.sources, c.notes} {
		watchers.Go(func() {
			select {
			case <-underCtx.Done():
			case <-wake:
				signal(wake)
				end()
			}
		})
	}
	return underCtx, func() {
		end()
		watchers.Wait()
	}
}

// taskCancel ends the context of one pass, and records whether a person asked
// for it through the task.
type taskCancel struct {
	stop        context.CancelFunc
	isRequested atomic.Bool
}

func newTaskCancel(ctx context.Context) (context.Context, *taskCancel) {
	inner, stop := context.WithCancel(ctx)
	return inner, &taskCancel{stop: stop}
}

func (c *taskCancel) request() {
	c.isRequested.Store(true)
	c.stop()
}

// currentSources are the sources a pass reports it is working on. Nothing reported leaves the last
// ones in place.
type currentSources struct {
	mu    sync.Mutex
	paths []string
}

func (c *currentSources) set(paths []string) {
	if len(paths) == 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.paths = slices.Clone(paths)
}

func (c *currentSources) get() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.paths)
}

func getEmbeddingSources(res vaultreading.EmbedResult) []string {
	if len(res.Active) > 0 {
		return res.Active
	}
	if res.CurrentSource != "" {
		return []string{res.CurrentSource}
	}
	return nil
}

func signal(wake chan struct{}) {
	select {
	case wake <- struct{}{}:
	default:
	}
}

// sessionHost is the worker a session runs its passes for.
type sessionHost interface {
	wakeRead()
	newPass(s *Session, rebuild bool) *pass
}

// Session is the work of one vault: the sources a recognition has written more
// of than their chunks account for, and the passes over the vault.
type Session struct {
	host    sessionHost
	signals *channelWakes
	vault   domain.Vault

	mu      sync.Mutex
	pending map[string]domain.Vault
}

func newVaultSession(w *Worker, v domain.Vault) *Session {
	signals := w.wakes.Load().getVaultWakes(v.ID)
	w.wakes.Store(signals)
	return &Session{host: w, signals: signals, vault: v}
}

// OpenSession directs committed writes to this vault before its first scan starts. It returns the run of the
// passes over the vault and the request that cuts a file again from its live text version.
func (w *Worker) OpenSession(v domain.Vault) (
	run func(ctx context.Context, rebuild bool, read ReadNotes), reportVersionsChanged func(v domain.Vault, path string),
) {
	session := newVaultSession(w, v)
	return session.Run, session.ReportVersionsChanged
}

// RequestCut requests that the source at a path be cut again from its text. A
// source is cut once however many batches wrote it.
func (s *Session) RequestCut(v domain.Vault, path string) {
	s.mu.Lock()
	if s.pending == nil {
		s.pending = map[string]domain.Vault{}
	}
	s.pending[path] = v
	s.mu.Unlock()
	s.host.wakeRead()
}

// ReportVersionsChanged requests that the file be cut again from its live text
// version. The index issues it whenever the versions of a file change.
func (s *Session) ReportVersionsChanged(v domain.Vault, path string) {
	s.RequestCut(v, path)
}

func (s *Session) drain() map[string]domain.Vault {
	s.mu.Lock()
	defer s.mu.Unlock()
	target := s.pending
	s.pending = nil
	return target
}

// Run is the first indexing of a vault, and then every indexing that arrives
// until ctx ends. rebuild indexes every file again in the first pass over the
// file texts.
func (s *Session) Run(ctx context.Context, rebuild bool, read ReadNotes) {
	s.host.newPass(s, rebuild).run(ctx, read)
}
