package windowsession

import (
	"context"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func TestAFileEventAsksForAPassOverTheChangedPathsOnly(t *testing.T) {
	passes := newTriggerPasses()
	passes.take()
	w := newTestWindow(t, nil)
	report := (&ChangeReporter{changes: w.changes}).newChangeReporter(passes, func([]string) {})

	report([]string{"links/talk.md"}, []string{"scans/page.png"}, false)
	report([]string{"links/talk.md"}, nil, false)

	isAll, paths := passes.take()
	if isAll || !slices.Equal(paths, []string{"links/talk.md", "scans/page.png"}) {
		t.Errorf("asked for all %v over %v, want the two paths alone", isAll, paths)
	}
	if isAll, paths := passes.take(); isAll || len(paths) != 0 {
		t.Errorf("a pass taken is asked for again: all %v over %v", isAll, paths)
	}
}

func TestAReloadAsksForAPassOverTheWholeVaultAndWakesTheNotesAndTheSources(t *testing.T) {
	w := newTestWindow(t, nil)
	passes := newTriggerPasses()
	passes.take()
	report := (&ChangeReporter{changes: w.changes, wake: w.wake}).newChangeReporter(passes, func([]string) {})

	report(nil, nil, true)

	if isAll, _ := passes.take(); !isAll {
		t.Error("a reload asked for no pass over the whole vault")
	}
	if notes, sources := w.wake.counts(); notes != 1 || sources != 1 {
		// The rescan behind a reload may have saved or removed notes.
		t.Errorf("woke the notes %d times and the sources %d times, want once each", notes, sources)
	}
}

func TestAChangedNoteWakesTheVectorsAndAnAssetWakesTheSources(t *testing.T) {
	w := newTestWindow(t, nil)
	report := (&ChangeReporter{changes: w.changes, wake: w.wake}).newChangeReporter(newTriggerPasses(), func([]string) {})

	report([]string{"links/talk.md"}, nil, false)
	report(nil, []string{"books/tide.epub"}, false)

	if notes, sources := w.wake.counts(); notes != 1 || sources != 1 {
		t.Errorf("woke the notes %d times and the sources %d times, want once each", notes, sources)
	}
	if len(w.wake.skipped) != 2 {
		t.Errorf("the canceled sources were cleared %d times, want for each change", len(w.wake.skipped))
	}
}

func TestAChangeIsShownToTheViewsAsEveryPathThatChanged(t *testing.T) {
	w := newTestWindow(t, nil)
	report := (&ChangeReporter{changes: w.changes}).newChangeReporter(newTriggerPasses(), func([]string) {})

	report([]string{"links/talk.md"}, []string{"scans/page.png"}, false)

	got := w.changes.all()
	if len(got) != 1 || !slices.Equal(got[0].Paths, []string{"links/talk.md", "scans/page.png"}) {
		t.Errorf("the views were told %v", got)
	}
}

func TestAChangedFileIsCheckedForAChangeOfItsLiveVersion(t *testing.T) {
	w := newTestWindow(t, nil)
	var checked []string
	report := (&ChangeReporter{changes: w.changes}).newChangeReporter(newTriggerPasses(), func(paths []string) { checked = append(checked, paths...) })

	report([]string{"links/talk.md"}, []string{"scans/page.png"}, false)

	if want := []string{"links/talk.md", "scans/page.png"}; !slices.Equal(checked, want) {
		t.Errorf("checked %v, want %v", checked, want)
	}
}

func TestAChangeOfTheVersionsOfAFileReachesTheWindow(t *testing.T) {
	w := newTestWindow(t, nil)
	var cut []string
	index := IndexSession{ReportVersionsChanged: func(_ domain.Vault, path string) { cut = append(cut, path) }}

	versionChangeReporter{changes: w.changes, index: index, triggers: newTriggerPasses()}.ReportVersionsChanged(domain.Vault{ID: "v1"}, "scans/page.png")

	got := w.changes.all()
	if len(got) != 1 || !slices.Equal(got[0].VersionPaths, []string{"scans/page.png"}) || len(got[0].Paths) != 0 {
		t.Errorf("the window received %v", got)
	}
	if !slices.Equal(cut, []string{"scans/page.png"}) {
		t.Errorf("the index cut %v, want the file whose versions changed", cut)
	}
}

// listing is a plugin host that declares no trigger and counts how often the triggers are read, and
// records the notes each pass over changed frontmatter ran over.
type listing struct {
	mu          sync.Mutex
	reads       int
	frontmatter [][]string
}

func (l *listing) ExecuteFrontmatter(_ context.Context, _ domain.Vault, paths []string) ([]string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.frontmatter = append(l.frontmatter, paths)
	return nil, nil
}

func (l *listing) listFrontmatterPasses() [][]string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.frontmatter)
}

func (l *listing) count() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.reads
}

func (l *listing) ExecuteAll(context.Context, domain.Vault) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.reads++
	return nil
}

func (l *listing) Execute(_ context.Context, _ domain.Vault, _ []string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.reads++
	return nil
}

func waitFor(t *testing.T, is func() bool) {
	t.Helper()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	deadline := time.After(5 * time.Second)
	for {
		if is() {
			return
		}
		select {
		case <-ticker.C:
		case <-deadline:
			t.Fatal("the condition never held")
		}
	}
}

func runPasses(t *testing.T) (passes *triggerPasses, passesRun func() int, changes chan<- struct{}) {
	t.Helper()
	runner := &listing{}
	line := make(chan struct{})
	passes = newTriggerPasses()
	go runTriggers(t.Context(), runner, domain.Vault{ID: "v1"}, passes, line, func(error) {})
	return passes, runner.count, line
}

func TestTheFirstPassRunsOverTheWholeVaultAndAnotherWaitsForARequest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		passes, passesRun, _ := runPasses(t)

		synctest.Wait()
		if got := passesRun(); got != 1 {
			t.Fatalf("%d passes ran with nothing asked for, want 1", got)
		}

		passes.requestPaths([]string{"links/a.md"})
		synctest.Wait()
		if got := passesRun(); got != 2 {
			t.Fatalf("%d passes ran after requesting paths, want 2", got)
		}
	})
}

func TestAChangeOfThePluginsAsksForAPassOverTheWholeVault(t *testing.T) {
	_, passesRun, changes := runPasses(t)
	waitFor(t, func() bool { return passesRun() == 1 })

	changes <- struct{}{}

	waitFor(t, func() bool { return passesRun() == 2 })
}

func TestANewVaultStartsWithAPassOverTheWholeVault(t *testing.T) {
	if isAll, _ := newTriggerPasses().take(); !isAll {
		t.Error("the passes of a vault opened start with none over the whole vault")
	}
}

// recording is a trigger runner that keeps the paths of the passes over paths.
type recording struct {
	mu    sync.Mutex
	paths []string
}

func (r *recording) ExecuteAll(context.Context, domain.Vault) error { return nil }

func (r *recording) Execute(_ context.Context, _ domain.Vault, paths []string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.paths = append(r.paths, paths...)
	return nil
}

func (r *recording) ExecuteFrontmatter(context.Context, domain.Vault, []string) ([]string, error) {
	return nil, nil
}

func (r *recording) get() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.paths)
}

func TestWritingAVersionRequestsAPassOverItsFile(t *testing.T) {
	w := newTestWindow(t, nil)
	runner := &recording{}
	passes := newTriggerPasses()
	go runTriggers(t.Context(), runner, domain.Vault{ID: "v1"}, passes, make(chan struct{}), func(error) {})
	waitFor(t, func() bool { isAll, _ := passes.take(); return !isAll })

	reporter := versionChangeReporter{changes: w.changes, index: IndexSession{ReportVersionsChanged: func(domain.Vault, string) {}}, triggers: passes}
	reporter.ReportVersionsChanged(domain.Vault{ID: "v1"}, "scans/page.png")

	waitFor(t, func() bool { return slices.Equal(runner.get(), []string{"scans/page.png"}) })
}

func TestNotesWhoseFrontmatterChangedGetAPassOfTheirOwnAfterAPassOverTheWholeVault(t *testing.T) {
	runner := &listing{}
	passes := newTriggerPasses()
	passes.requestFrontmatter([]string{"notes/b.md", "notes/a.md"})
	passes.requestFrontmatter([]string{"notes/a.md"})
	go runTriggers(t.Context(), runner, domain.Vault{ID: "v1"}, passes, make(chan struct{}), func(error) {})

	waitFor(t, func() bool { return len(runner.listFrontmatterPasses()) == 1 })
	if got := runner.listFrontmatterPasses()[0]; !slices.Equal(got, []string{"notes/a.md", "notes/b.md"}) {
		t.Errorf("the frontmatter pass ran over %v, want both notes once", got)
	}
	if got := runner.count(); got != 1 {
		t.Errorf("%d passes over the vault ran, want 1", got)
	}

	passes.requestFrontmatter([]string{"notes/c.md"})
	waitFor(t, func() bool { return len(runner.listFrontmatterPasses()) == 2 })
	if got := runner.count(); got != 1 {
		t.Errorf("a frontmatter change ran %d passes over the files, want none beyond the first", got-1)
	}
}

func TestKeepFrontmatterAddsToNextPassWithoutSignal(t *testing.T) {
	passes := newTriggerPasses()
	passes.take()
	passes.keepFrontmatter([]string{"notes/a.md"})

	select {
	case <-passes.wake:
		t.Error("a note kept for the next pass started a pass")
	default:
	}
	passes.requestFrontmatter([]string{"notes/b.md"})
	if got := passes.takeFrontmatter(); !slices.Equal(got, []string{"notes/a.md", "notes/b.md"}) {
		t.Errorf("the next frontmatter pass runs over %v, want the kept note with the changed one", got)
	}
}
