package indexing

import (
	"context"
	"errors"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchsource"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vaultreading"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/work"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// pass is the indexing of one vault, on the one goroutine that runs it. isIndexChanged is set by a step whose
// counts show a change of the index and cleared by the index-changed notification; it carries over to the
// steps that follow at once. quietTimer runs from the last note write until the quiet period has passed.
// paused holds the vector passes while the search source refuses to index.
type pass struct {
	env            passEnv
	events         Events
	waits          wakeWaits
	vectorSkips    SkippedVectors
	textSkips      SkippedTexts
	drainSources   func() map[string]domain.Vault
	v              domain.Vault
	isRebuild      bool
	isIndexChanged bool
	quietTimer     <-chan time.Time
	paused         sourcePause
}

// passEnv is what a pass takes from the worker it runs for.
type passEnv interface {
	openReading(ctx context.Context, v domain.Vault, rebuild bool) (ReadWholeVault, error)
	planVectors(ctx context.Context, v domain.Vault) vectorPlan
	waitUntil(at time.Time) <-chan time.Time
	waitForQuiet() <-chan time.Time
	notifyIndexChanged(ctx context.Context, v domain.Vault)
}

func (p *pass) run(ctx context.Context, read ReadNotes) {
	// The file texts come after the notes: a vault is useful the moment its
	// notes answer, and a library takes minutes to cut and hours to embed. An index is
	// a cache, so neither has to finish.
	isStopped := false
	if p.readNotes(ctx, read) {
		isStopped = p.indexTexts(ctx)
	}
	p.reportIndexChanged(ctx, isStopped)

	// A vault whose first indexing failed still receives writes, so the wait
	// proceeds regardless of the indexing outcome.
	for {
		select {
		case <-ctx.Done():
			return
		case <-p.waits.getSourcesWake():
			p.reportIndexChanged(ctx, p.indexTexts(ctx))
		case <-p.waits.readWakeChannel():
			p.reportIndexChanged(ctx, p.embedRecognized(ctx))
		case <-p.waits.getNotesWake():
			// The wake is sent only after notes were saved or removed. Every write puts the pass off again.
			p.isIndexChanged = true
			p.quietTimer = p.env.waitForQuiet()
		case <-p.quietTimer:
			p.quietTimer = nil
			p.reportIndexChanged(ctx, p.embed(ctx))
		case <-p.paused.timer:
			p.paused.timer = nil
			p.reportIndexChanged(ctx, p.embed(ctx))
		}
	}
}

func (p *pass) reportIndexChanged(ctx context.Context, isStoppedByWake bool) {
	if !p.isIndexChanged || ctx.Err() != nil || isStoppedByWake || p.quietTimer != nil || p.waits.hasWakes() {
		return
	}
	p.isIndexChanged = false
	p.env.notifyIndexChanged(ctx, p.v)
}

func (p *pass) recordIndexChanged(isChanged bool) {
	p.isIndexChanged = p.isIndexChanged || isChanged
}

func (p *pass) readNotes(ctx context.Context, read ReadNotes) bool {
	events := p.events
	defer events.FinishTask(work.WalkingNotes)

	events.ReportTask(work.Task{ID: work.WalkingNotes, Title: "Indexing the vault"})
	res, err := read(ctx, nil)
	// The counts cover what was written before a cancel or a failure.
	p.recordIndexChanged(res.Indexed > 0 || res.Removed > 0)

	switch {
	case err == nil:
	case errors.Is(err, context.Canceled):
		// Stopped on request. The stored data is correct up to that point.
		return false
	default:
		events.ReportError(err)
		return false
	}

	events.ReportNotes(p.v, res.Notes)
	return true
}

func (p *pass) embedRecognized(ctx context.Context) (isStoppedByWake bool) {
	target := p.drainSources()
	if len(target) == 0 {
		return false
	}
	for path, of := range target {
		p.cutSource(ctx, of, path)
	}
	return p.embed(ctx)
}

func (p *pass) indexTexts(ctx context.Context) (isStoppedByWake bool) {
	rebuild := p.isRebuild
	p.isRebuild = false
	events := p.events
	making, err := p.env.openReading(ctx, p.v, rebuild)
	if err != nil {
		events.ReportTask(work.Task{ID: work.IndexingTexts, Title: taskIndexingTexts, Error: err.Error()})
		return false
	}
	texts, cancel := newTaskCancel(ctx)
	defer cancel.stop()
	var current currentSources
	reporting := ReadCallbacks{IsTextSkipped: p.textSkips.IsSkipped, NotifyTextsProgress: func(res vaultreading.IndexResult) {
		if res.CurrentSource != "" {
			current.set([]string{res.CurrentSource})
		}
		events.ReportTask(work.Task{
			ID: work.IndexingTexts, Title: taskIndexingTexts, About: res.CurrentSource,
			// Every file the walk found leaves this pass one of four ways, and all
			// four count as done.
			Count:  int64(res.Extracted + res.Unchanged + res.Unreadable + res.Vanished),
			Total:  int64(res.Seen),
			Cancel: cancel.request,
		})
	}}

	events.ReportTask(work.Task{ID: work.IndexingTexts, Title: taskIndexingTexts, Cancel: cancel.request})
	res, read := making.IndexTexts(texts, p.v, reporting)
	p.recordIndexChanged(res.Extracted > 0 || res.Removed > 0)
	switch {
	case read == nil:
		if res.Extracted > 0 {
			events.ReportTexts(p.v, res)
		}
		events.FinishTask(work.IndexingTexts)
	case errors.Is(read, context.Canceled):
		// Stopped on request. The cut data is correct up to that point, and a
		// source a person canceled is left uncut until it changes.
		if cancel.isRequested.Load() {
			for _, path := range current.get() {
				p.textSkips.Add(path)
			}
		}
		events.FinishTask(work.IndexingTexts)
	default:
		// A failed pass stays in the task list until the user dismisses it.
		events.ReportTask(work.Task{ID: work.IndexingTexts, Title: taskIndexingTexts, Error: read.Error()})
	}

	return p.embed(ctx)
}

func (p *pass) cutSource(ctx context.Context, v domain.Vault, path string) {
	if p.textSkips.IsSkipped(path) {
		return
	}
	events := p.events
	failed := func(err error) {
		events.ReportTask(work.Task{ID: work.IndexingTexts, Title: taskIndexingTexts, About: path, Error: err.Error()})
	}

	making, err := p.env.openReading(ctx, v, false)
	if err != nil {
		failed(err)
		return
	}
	res, err := making.CutOne(ctx, v, path)
	p.recordIndexChanged(res.Extracted > 0 || res.Removed > 0)
	switch {
	case err == nil:
		// A cut that failed before this one is over.
		events.FinishTask(work.IndexingTexts)
	case !errors.Is(err, context.Canceled):
		failed(err)
	}
}

func (p *pass) embed(ctx context.Context) (isStoppedByWake bool) {
	plan := p.env.planVectors(ctx, p.v)
	if plan.source != p.paused.source {
		p.paused.timer = nil
	}
	if !plan.source.IsDescribed() || p.paused.timer != nil {
		return false
	}
	if !plan.hasPending {
		p.events.FinishTask(work.MakingVectors)
		return false
	}

	limit, stop := p.waits.stopOnWake(ctx)
	defer stop()

	res, isStopped := p.makeVectors(ctx, limit, plan)
	p.recordIndexChanged(res.Embedded > 0)
	return isStopped
}

// vectorPlan is what a vector pass must create, computed once before the pass starts. Chunks are
// discovered a few hundred at a time, so a total derived during the pass would keep growing. source is the
// description of the search source the plan was made for, the zero description where there is none.
type vectorPlan struct {
	source     searchsource.Description
	pending    int64
	hasPending bool
	skipped    int64
	generation uint64
}

func (w *Worker) planVectors(ctx context.Context, v domain.Vault) vectorPlan {
	plan := vectorPlan{}
	if w.source != nil {
		plan.source = w.source.Describe()
	}
	if !plan.source.IsDescribed() {
		return plan
	}
	plan.skipped, plan.generation = w.vectorSkips.ReadChunks()
	if w.vectorCounts == nil {
		plan.hasPending = true
		return plan
	}
	progress, err := w.vectorCounts(ctx, v)
	if err != nil {
		plan.hasPending = true
		return plan
	}
	plan.skipped = min(plan.skipped, max(0, progress.TotalCount-progress.EmbeddedCount))
	plan.pending = max(0, progress.TotalCount-progress.EmbeddedCount-plan.skipped)
	plan.hasPending = plan.pending > 0
	if !plan.hasPending && w.hasPendingCollections != nil {
		pending, err := w.hasPendingCollections(ctx, v.ID, plan.source.Recipe())
		plan.hasPending = pending || err != nil
	}
	return plan
}

func (plan vectorPlan) getTotal(res vaultreading.EmbedResult) int64 {
	if plan.pending == 0 {
		return 0
	}
	found := max(0, int64(res.Skipped)-plan.skipped)
	return max(int64(res.Embedded), plan.pending-found)
}

func (p *pass) makeVectors(
	ctx, limit context.Context, plan vectorPlan,
) (res vaultreading.EmbedResult, isStoppedByWake bool) {
	events := p.events
	failed := func(err error) {
		events.ReportTask(work.Task{ID: work.MakingVectors, Title: "Indexing", Error: err.Error()})
	}

	making, err := p.env.openReading(ctx, p.v, false)
	if err != nil {
		failed(err)
		return vaultreading.EmbedResult{}, false
	}
	// Progress is reported for the source currently open. The task enters the
	// list when the first source opens, and a progress share is reported once a
	// vector has been created, counted against the total pending.
	items, cancel := newTaskCancel(limit)
	defer cancel.stop()
	var current currentSources
	reporting := ReadCallbacks{IsVectorSkipped: p.vectorSkips.IsSkipped, NotifyVectorsProgress: func(res vaultreading.EmbedResult) {
		current.set(getEmbeddingSources(res))
		pos := work.Task{ID: work.MakingVectors, Title: "Indexing", About: res.CurrentSource, Cancel: cancel.request}
		if res.Embedded > 0 {
			pos.Count, pos.Total = int64(res.Embedded), plan.getTotal(res)
		}
		events.ReportTask(pos)
	}}

	res, err = making.MakeVectors(items, p.v, reporting)
	switch {
	case err == nil:
		p.vectorSkips.SetChunks(res.Skipped, plan.generation)
		events.FinishTask(work.MakingVectors)
		return res, false
	case errors.Is(err, context.Canceled):
		// The source a person canceled gets no vectors until it changes; the
		// next pass embeds the others.
		if cancel.isRequested.Load() {
			for _, path := range current.get() {
				p.vectorSkips.Add(path)
			}
		}
		events.FinishTask(work.MakingVectors)
		// The step limit ends on a wake or with the session; a person's cancel ends only the step.
		return res, !cancel.isRequested.Load() && limit.Err() != nil && ctx.Err() == nil
	default:
		if pause, isPause := errors.AsType[*searchsource.PauseError](err); isPause {
			p.pause(pause.Until, plan.source)
			return res, false
		}
		// A vault missing vectors is searched by its text alone.
		failed(err)
	}
	return res, false
}

func (p *pass) pause(until time.Time, source searchsource.Description) {
	p.events.ReportTask(work.Task{
		ID:    work.MakingVectors,
		Title: "Search by meaning is paused",
		About: "until " + until.UTC().Format("2 January 2006"),
		Kind:  work.KindNotice,
	})
	p.paused = sourcePause{timer: p.env.waitUntil(until), source: source}
}

// sourcePause is a refusal of the search source to index: timer runs until the next try, and a
// description other than source, the one that refused, ends it.
type sourcePause struct {
	timer  <-chan time.Time
	source searchsource.Description
}
