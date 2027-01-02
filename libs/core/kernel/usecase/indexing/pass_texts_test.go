package indexing

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vaultreading"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/work"
	"github.com/jiva-studio/numen/libs/core/kernel/port/searchsourceport"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

type textWalk struct {
	*steps
	walk func(context.Context, func(vaultreading.IndexResult)) (vaultreading.IndexResult, error)
}

func (w textWalk) IndexWithProgress(
	ctx context.Context, _ domain.Vault, progress func(vaultreading.IndexResult), _ func(string) bool,
) (vaultreading.IndexResult, error) {
	return w.walk(ctx, progress)
}

type passReports struct {
	*recorder
	texts   []vaultreading.IndexResult
	failure error
}

func (r *passReports) ReportTexts(_ domain.Vault, result vaultreading.IndexResult) {
	r.texts = append(r.texts, result)
}

func (r *passReports) ReportError(err error) { r.failure = err }

func newTextPass(s *session, index TextIndexer) (*pass, *passReports) {
	reports := &passReports{recorder: s.events}
	s.worker.events = reports
	s.worker.reading = func(context.Context, searchsourceport.Source, domain.Vault, bool) (ReadWholeVault, error) {
		return NewReadWholeVault(s.steps, index, s.steps.EmbedWithProgress), nil
	}
	return s.worker.newPass(s.run, false), reports
}

func TestTextPassReportsFailureToOpenTheVaultWithoutStartingTheWalk(t *testing.T) {
	s := newSession(false)
	p, reports := newTextPass(s, s.steps)
	failure := errors.New("cannot open vault")
	s.worker.reading = func(context.Context, searchsourceport.Source, domain.Vault, bool) (ReadWholeVault, error) {
		return ReadWholeVault{}, failure
	}
	if stopped := p.indexTexts(t.Context()); stopped {
		t.Error("opening failure was reported as a wake")
	}
	task := findTask(t, s.events, work.IndexingTexts)
	if task == nil || task.Error != textsFailed || !errors.Is(task.Cause, failure) || len(reports.texts) != 0 {
		t.Errorf("task = %+v, reports = %v", task, reports.texts)
	}
}

func TestTextPassReportsThePathOfTheFailedSource(t *testing.T) {
	s := newSession(false)
	p, _ := newTextPass(s, s.steps)
	failure := errors.New("cannot open vault")
	s.worker.reading = func(context.Context, searchsourceport.Source, domain.Vault, bool) (ReadWholeVault, error) {
		return ReadWholeVault{}, failure
	}
	p.cutSource(t.Context(), s.v, "book.pdf")
	task := findTask(t, s.events, work.IndexingTexts)
	if task == nil || task.About != "book.pdf" || task.Error != textsFailed || !errors.Is(task.Cause, failure) {
		t.Errorf("task = %+v", task)
	}
}

func TestVectorProgressAccountsForNewSkipsWithoutLosingCompletedWork(t *testing.T) {
	for _, tc := range []struct {
		name string
		plan vectorPlan
		res  vaultreading.EmbedResult
		want int64
	}{
		{"unknown total", vectorPlan{}, vaultreading.EmbedResult{Embedded: 2}, 0},
		{"previous skips only", vectorPlan{pending: 8, skipped: 3}, vaultreading.EmbedResult{Embedded: 2, Skipped: 2}, 8},
		{"new skips", vectorPlan{pending: 8, skipped: 3}, vaultreading.EmbedResult{Embedded: 2, Skipped: 5}, 6},
		{"more work than planned", vectorPlan{pending: 3}, vaultreading.EmbedResult{Embedded: 4}, 4},
	} {
		if got := tc.plan.getTotal(tc.res); got != tc.want {
			t.Errorf("%s: total = %d, want %d", tc.name, got, tc.want)
		}
	}
}

func TestVectorPlanBoundsSkipsByRemainingWork(t *testing.T) {
	s := newSession(true)
	s.worker.vectorSkips.SetChunks(3, 0)
	for _, tc := range []struct {
		total, embedded, skipped, pending int64
	}{
		{12, 5, 3, 4},
		{6, 5, 1, 0},
		{5, 5, 0, 0},
		{4, 5, 0, 0},
	} {
		s.worker.vectorCounts = func(context.Context, domain.Vault) (EmbeddingProgress, error) {
			return EmbeddingProgress{TotalCount: tc.total, EmbeddedCount: tc.embedded}, nil
		}
		plan := s.worker.planVectors(t.Context(), s.v)
		if plan.pending != tc.pending || plan.skipped != tc.skipped || plan.hasPending != (tc.pending > 0) {
			t.Errorf("counts = %v, plan = %+v", tc, plan)
		}
	}
	s.worker.vectorCounts = func(context.Context, domain.Vault) (EmbeddingProgress, error) {
		return EmbeddingProgress{}, errors.New("cannot count")
	}
	if plan := s.worker.planVectors(t.Context(), s.v); !plan.hasPending {
		t.Error("an unavailable count suppressed the vector pass")
	}
}

func TestIndexNotificationWaitsForTheFinalPass(t *testing.T) {
	s := newSession(false)
	p := s.worker.newPass(s.run, false)
	p.isIndexChanged = true
	p.quietTimer = s.steps.startTimer(QuietPeriod)
	p.reportIndexChanged(t.Context(), false)
	p.quietTimer = nil
	p.reportIndexChanged(t.Context(), true)
	s.worker.WakeSources()
	p.reportIndexChanged(t.Context(), false)
	<-s.run.signals.getSourcesWake()
	if got := s.getHeard(); len(got) != 0 {
		t.Fatalf("notifications during pending work = %v", got)
	}
	p.reportIndexChanged(t.Context(), false)
	p.reportIndexChanged(t.Context(), false)
	if got := s.getHeard(); len(got) != 1 {
		t.Errorf("notifications after the pass = %v", got)
	}
}

func TestSourceIndexingReportsChangesAndFailures(t *testing.T) {
	s := newSession(false)
	p, _ := newTextPass(s, s.steps)
	for _, result := range []vaultreading.IndexResult{{Extracted: 1}, {Removed: 1}, {Unchanged: 1}} {
		s.steps.cuts = []vaultreading.IndexResult{result}
		p.isIndexChanged = false
		p.cutSource(t.Context(), s.v, "book.pdf")
		if p.isIndexChanged != (result.Extracted > 0 || result.Removed > 0) {
			t.Errorf("result = %v, index changed = %v", result, p.isIndexChanged)
		}
	}
	s.worker.reading = func(context.Context, searchsourceport.Source, domain.Vault, bool) (ReadWholeVault, error) {
		return ReadWholeVault{}, errors.New("unavailable")
	}
	if _, stopped := p.makeVectors(t.Context(), t.Context(), vectorPlan{}); stopped {
		t.Error("an opening failure was reported as a wake")
	}
	if task := findTask(t, s.events, work.MakingVectors); task == nil || task.Error == "" {
		t.Errorf("vector failure = %v", task)
	}
}

func TestTextProgressCountsAllFourOutcomesAndReportsTheCompletedPass(t *testing.T) {
	s := newSession(false)
	result := vaultreading.IndexResult{
		Seen: 9, Extracted: 2, Unchanged: 3, Unreadable: 1, Vanished: 2, CurrentSource: "Books/Coast.pdf",
	}
	walk := &textWalk{steps: s.steps, walk: func(_ context.Context, progress func(vaultreading.IndexResult)) (vaultreading.IndexResult, error) {
		start := findTask(t, s.events, work.IndexingTexts)
		if start == nil || start.Title != "task.indexTexts" || start.Cancel == nil {
			t.Fatalf("task at the start of the walk: %+v", start)
		}
		progress(result)
		task := findTask(t, s.events, work.IndexingTexts)
		if task == nil || task.About != result.CurrentSource || task.Count != 8 || task.Total != 9 || task.Cancel == nil {
			t.Fatalf("task during the walk: %+v", task)
		}
		return result, nil
	}}
	p, reports := newTextPass(s, walk)
	p.indexTexts(t.Context())
	if task := findTask(t, s.events, work.IndexingTexts); task != nil {
		t.Errorf("completed task still listed: %+v", task)
	}
	if len(reports.texts) != 1 || reports.texts[0] != result {
		t.Errorf("text reports: %+v", reports.texts)
	}
	walk.walk = func(context.Context, func(vaultreading.IndexResult)) (vaultreading.IndexResult, error) {
		return vaultreading.IndexResult{Seen: 1, Unchanged: 1}, nil
	}
	p.indexTexts(t.Context())
	if len(reports.texts) != 1 {
		t.Errorf("the unchanged pass reported texts: %+v", reports.texts)
	}
}

func TestCancelingTheTextTaskSkipsOnlyTheLastSourceUntilItChanges(t *testing.T) {
	s := newSession(false)
	const first, current = "Books/River.pdf", "Books/Coast.pdf"
	walk := textWalk{steps: s.steps, walk: func(ctx context.Context, progress func(vaultreading.IndexResult)) (vaultreading.IndexResult, error) {
		progress(vaultreading.IndexResult{Seen: 2, CurrentSource: first})
		progress(vaultreading.IndexResult{Seen: 2, Extracted: 1, CurrentSource: current})
		progress(vaultreading.IndexResult{Seen: 2, Extracted: 1})
		if !s.events.tasks.Cancel(work.IndexingTexts) || !errors.Is(ctx.Err(), context.Canceled) {
			t.Fatal("the task did not cancel its walk")
		}
		return vaultreading.IndexResult{Seen: 2, Extracted: 1}, ctx.Err()
	}}
	p, reports := newTextPass(s, walk)
	p.indexTexts(t.Context())
	if task := findTask(t, s.events, work.IndexingTexts); task != nil || len(reports.texts) != 0 {
		t.Fatalf("canceled task: %+v, reported texts: %+v", task, reports.texts)
	}
	if p.textSkips.IsSkipped(first) || !p.textSkips.IsSkipped(current) {
		t.Fatal("the skipped sources differ from the one the person canceled")
	}
	s.steps.cuts = []vaultreading.IndexResult{{Extracted: 1}}
	p.cutSource(t.Context(), s.v, current)
	if len(s.steps.cuts) != 1 {
		t.Fatal("the canceled source was cut again")
	}
	s.worker.ClearSkips([]string{current})
	p.cutSource(t.Context(), s.v, current)
	if len(s.steps.cuts) != 0 {
		t.Fatal("the changed source was not cut")
	}
}

func TestAStoppedWalkKeepsTheChangeAndOnlyAFailureStaysListed(t *testing.T) {
	failure := errors.New("cannot read the book")
	for _, tc := range []struct {
		name string
		err  error
	}{
		{"canceled", context.Canceled},
		{"failed", failure},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newSession(false)
			walk := textWalk{steps: s.steps, walk: func(_ context.Context, progress func(vaultreading.IndexResult)) (vaultreading.IndexResult, error) {
				progress(vaultreading.IndexResult{CurrentSource: "Books/Coast.pdf"})
				return vaultreading.IndexResult{Removed: 1}, tc.err
			}}
			p, reports := newTextPass(s, walk)
			p.indexTexts(t.Context())
			p.reportIndexChanged(t.Context(), false)
			if len(s.getHeard()) != 1 || len(reports.texts) != 0 || p.textSkips.IsSkipped("Books/Coast.pdf") {
				t.Errorf("index changes: %+v, text reports: %+v, skipped: %v", s.getHeard(), reports.texts, p.textSkips.IsSkipped("Books/Coast.pdf"))
			}
			task := findTask(t, s.events, work.IndexingTexts)
			if errors.Is(tc.err, context.Canceled) {
				if task != nil {
					t.Errorf("canceled task still listed: %+v", task)
				}
			} else if task == nil || task.Error != "task.indexTexts.failed" || !errors.Is(task.Cause, failure) {
				t.Errorf("failed task: %+v", task)
			}
		})
	}
}

func TestAStoppedNoteWalkReportsOnlyTheChangesItMade(t *testing.T) {
	failure := errors.New("cannot read the next note")
	for _, tc := range []struct {
		name string
		err  error
		want error
	}{
		{"canceled", context.Canceled, nil},
		{"failed", failure, failure},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newSession(false)
			p, reports := newTextPass(s, s.steps)
			continued := p.readNotes(t.Context(), func(context.Context, func()) (vaultreading.ScanResult, error) {
				task := findTask(t, s.events, work.WalkingNotes)
				if task == nil || task.Title != "task.indexVault" {
					t.Fatalf("walking task: %+v", task)
				}
				return vaultreading.ScanResult{Removed: 1}, tc.err
			})
			p.reportIndexChanged(t.Context(), false)
			p.reportIndexChanged(t.Context(), false)
			if continued || findTask(t, s.events, work.WalkingNotes) != nil || !errors.Is(reports.failure, tc.want) || len(s.getHeard()) != 1 {
				t.Errorf("continue: %v, tasks: %+v, error: %v, notifications: %+v", continued, s.events.tasks.List(), reports.failure, s.getHeard())
			}
		})
	}
}
