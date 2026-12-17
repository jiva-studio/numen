package indexing

import (
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/indexskips"

	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchsource"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/vaultreading"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/work"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/sourcefake"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// pausing is a model that refuses every text until a time while its limit is used up, and counts the calls.
type pausing struct {
	*fakeEmbedder
	until time.Time

	mu       sync.Mutex
	isPaused bool
	calls    int
}

func (p *pausing) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	p.mu.Lock()
	p.calls++
	isPaused := p.isPaused
	p.mu.Unlock()
	if isPaused {
		return nil, &searchsource.PauseError{Until: p.until}
	}
	return p.fakeEmbedder.Embed(ctx, texts)
}

func (p *pausing) getCalls() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.calls
}

func (p *pausing) resume() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.isPaused = false
}

// startedTimer is one timer a pass started, and how long it was set for.
type startedTimer struct {
	d    time.Duration
	fire chan time.Time
}

// manualTimers are the timers of a pass, which fire only when a test fires them.
type manualTimers struct {
	mu      sync.Mutex
	started []startedTimer
}

func (m *manualTimers) start(d time.Duration) <-chan time.Time {
	m.mu.Lock()
	defer m.mu.Unlock()
	fire := make(chan time.Time, 1)
	m.started = append(m.started, startedTimer{d: d, fire: fire})
	return fire
}

func (m *manualTimers) waitFor(t *testing.T, d time.Duration) chan time.Time {
	t.Helper()
	deadline := time.After(10 * time.Second)
	for {
		m.mu.Lock()
		for _, one := range m.started {
			if one.d == d {
				m.mu.Unlock()
				return one.fire
			}
		}
		m.mu.Unlock()
		select {
		case <-deadline:
			t.Fatalf("the pass never started a timer of %v", d)
		case <-time.After(time.Millisecond):
		}
	}
}

func (m *manualTimers) count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.started)
}

func waitUntil(t *testing.T, what string, isDone func() bool) {
	t.Helper()
	deadline := time.After(10 * time.Second)
	for !isDone() {
		select {
		case <-deadline:
			t.Fatalf("the pass never reached %s", what)
		case <-time.After(time.Millisecond):
		}
	}
}

func waitForTask(t *testing.T, events *recorder, about string, isDone func(*work.Task) bool) *work.Task {
	t.Helper()
	deadline := time.After(10 * time.Second)
	for {
		task := findTask(t, events, work.MakingVectors)
		if isDone(task) {
			return task
		}
		select {
		case <-deadline:
			t.Fatalf("the list never showed %s: %+v", about, task)
		case <-time.After(time.Millisecond):
		}
	}
}

func testAPauseOfTheSourceHoldsIndexingUntilItsTime(t *testing.T, openReading openFunc) {
	t.Helper()
	now := time.Date(2026, time.December, 17, 9, 0, 0, 0, time.UTC)
	until := now.Add(36 * time.Hour)
	model := &pausing{fakeEmbedder: &fakeEmbedder{dims: 64}, until: until, isPaused: true}
	made, db := openReading(t)
	fit(t, db, model)
	v := made.newVault(t, map[string]string{"Note.md": noteWith(getBeforeNames(), 200)})
	cut(t, made, db, v)
	events := newRecorder()
	timers := &manualTimers{}
	recipe := model.Describe().Recipe()
	worker := NewWorker(Config{
		VectorSkips: indexskips.NewVectorSkips(), TextSkips: indexskips.NewTextSkips(),
		Reading: made.ReadWholeVault,
		Source:  sourcefake.Wrap(model),
		VectorCounts: func(ctx context.Context, v domain.Vault) (EmbeddingProgress, error) {
			total, embedded, err := db.Progress.GetProgress(ctx, v.ID, recipe)
			return EmbeddingProgress{TotalCount: total, EmbeddedCount: embedded}, err
		},
		Events:      events,
		Quiet:       time.Minute,
		CreateTimer: timers.start,
		Now:         func() time.Time { return now },
	})
	ctx, cancel := context.WithCancel(t.Context())
	ended := make(chan struct{})
	t.Cleanup(func() {
		cancel()
		<-ended
	})
	run, _ := worker.OpenSession(v)
	go func() {
		defer close(ended)
		run(ctx, false, func(context.Context, func()) (vaultreading.ScanResult, error) { return vaultreading.ScanResult{}, nil })
	}()

	resumeTimer := timers.waitFor(t, 36*time.Hour)
	paused := waitForTask(t, events, "the pause", func(task *work.Task) bool { return task != nil && task.Kind == work.KindNotice })
	if paused.Error != "" || !strings.Contains(paused.Title+" "+paused.About, "paused") || !strings.Contains(paused.About, until.UTC().Format("2 January 2006")) {
		t.Errorf("the list shows %+v, want the search by meaning paused until %v", *paused, until)
	}
	asked := model.getCalls()

	worker.WakeNotes()
	quiet := timers.waitFor(t, time.Minute)
	quiet <- now
	// The pass runs on one goroutine, so once it starts the timer of a later note write, it has handled the
	// end of the quiet period before it.
	waitUntil(t, "the end of the quiet period taken", func() bool { return len(quiet) == 0 })
	started := timers.count()
	worker.WakeNotes()
	waitUntil(t, "the timer of the next write", func() bool { return timers.count() > started })
	if got := model.getCalls(); got != asked {
		t.Fatalf("the source was asked %d times more before its time", got-asked)
	}

	model.resume()
	resumeTimer <- until
	waitForTask(t, events, "the vectors made", func(task *work.Task) bool { return task == nil })
	if model.getCalls() == asked {
		t.Error("the source was not asked again once its time came")
	}
	total, embedded, err := db.Progress.GetProgress(t.Context(), v.ID, recipe)
	if err != nil || total == 0 || embedded != total {
		t.Errorf("after the pause %d of %d chunks carry a vector, %v", embedded, total, err)
	}
}
