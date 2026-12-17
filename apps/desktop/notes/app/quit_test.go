package app

import (
	"context"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

// screen records the window going out of sight and returning to it.
type screen struct {
	mu     sync.Mutex
	events []string
}

func (t *windowTracker) getCount() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.count
}

func makeScreen() *screen { return &screen{} }

func (s *screen) sight() visibility {
	return visibility{hide: func() { s.mark("hide") }, show: func() { s.mark("show") }}
}

func (s *screen) mark(what string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, what)
}

func (s *screen) was() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.events)
}

// settler is a flush whose results a test supplies, and which records how many
// times it was called.
type settler struct {
	mu        sync.Mutex
	answers   []bool
	callCount int
	begun     chan struct{}
	until     chan struct{}
	onSettle  func()
}

func newSettler(answers ...bool) *settler {
	return &settler{answers: answers, begun: make(chan struct{}, len(answers)+1)}
}

func (s *settler) settle(context.Context) bool {
	s.mu.Lock()
	target, onSettle := s.until, s.onSettle
	answer := true
	if s.callCount < len(s.answers) {
		answer = s.answers[s.callCount]
	}
	s.callCount++
	s.mu.Unlock()

	if onSettle != nil {
		onSettle()
	}

	select {
	case s.begun <- struct{}{}:
	default:
	}
	if target != nil {
		<-target
	}
	return answer
}

func (s *settler) getSettledCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.callCount
}

// windowVault is the flush of the window's pages: final for the last window
// and the quit, keepOpen for a window that closes while another stays. A final
// flush that succeeds closes it.
type windowVault struct {
	final    *settler
	keepOpen *settler

	mu       sync.Mutex
	isClosed bool
}

func newWindowVault(final, keepOpen *settler) *windowVault {
	return &windowVault{final: final, keepOpen: keepOpen}
}

func (v *windowVault) FlushPending(ctx context.Context) bool {
	if v.CanQuit() {
		return true
	}
	isFlushed := v.final.settle(ctx)
	v.mu.Lock()
	defer v.mu.Unlock()
	v.isClosed = isFlushed
	return isFlushed
}

func (v *windowVault) FlushPendingKeepOpen(ctx context.Context) bool {
	return v.keepOpen.settle(ctx)
}

func (v *windowVault) CanQuit() bool {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.isClosed
}

// TestRequestQuit_WaitsWhileQuestionPending. The goroutine remaining after a quit
// may only cancel the quit: the user is responding to a prompt, and the
// application must not exit while it is open.
func TestRequestQuit_WaitsWhileQuestionPending(t *testing.T) {
	vault := newSettler(false)
	g := newWindowVault(vault, nil)

	quit := make(chan struct{}, 1)
	if requestQuit(g, makeScreen().sight(), func() { quit <- struct{}{} }) {
		t.Fatal("the quit went before the vault settled")
	}

	select {
	case <-quit:
		t.Fatal("a question standing quit the application")
	case <-time.After(300 * time.Millisecond):
	}
}

func TestRequestedQuitProceedsOnceVaultIsFlushed(t *testing.T) {
	vault := newSettler(true)
	g := newWindowVault(vault, nil)

	quit := make(chan struct{}, 1)
	if requestQuit(g, makeScreen().sight(), func() { quit <- struct{}{} }) {
		t.Fatal("the quit went before the vault settled")
	}

	select {
	case <-quit:
	case <-time.After(5 * time.Second):
		t.Fatal("the quit was never asked for again")
	}
	if !requestQuit(g, makeScreen().sight(), func() { t.Error("a settled vault was quit twice") }) {
		t.Error("a settled vault rejected the quit")
	}
}

// TestCloseWindow_RepeatsCloseAfterPromptResolved. The user responds, the page
// reports nothing pending, and the requested close proceeds.
func TestCloseWindow_RepeatsCloseAfterPromptResolved(t *testing.T) {
	vault := newSettler(false)
	g := newWindowVault(vault, nil)

	person := make(chan struct{})
	reply := func(context.Context) bool {
		<-person
		return true
	}
	again := make(chan struct{}, 1)

	if closeWindow(t.Context(), g, makeScreen().sight(), reply, func() { again <- struct{}{} }) {
		t.Fatal("a question standing let the window go")
	}
	select {
	case <-again:
		t.Fatal("the close was asked for again before the person answered")
	case <-time.After(200 * time.Millisecond):
	}

	close(person)

	select {
	case <-again:
	case <-time.After(5 * time.Second):
		t.Fatal("the close was never asked for again")
	}
}

// TestCloseWindow_NoRepeatWhenPageClosed. A page that raised a prompt and then
// closed reports nothing more, and the window stays as the user left it.
func TestCloseWindow_NoRepeatWhenPageClosed(t *testing.T) {
	vault := newSettler(false)
	g := newWindowVault(vault, nil)
	observed := makeScreen()

	again := make(chan struct{}, 1)
	if closeWindow(t.Context(), g, observed.sight(), func(context.Context) bool { return false }, func() {
		again <- struct{}{}
	}) {
		t.Fatal("a question standing let the window go")
	}
	if was := observed.was(); !slices.Equal(was, []string{"hide", "show"}) {
		t.Errorf("the window was %v, want [hide show]", was)
	}

	select {
	case <-again:
		t.Fatal("the close was asked for again with the question unanswered")
	case <-time.After(300 * time.Millisecond):
	}
}

func TestWindowWithFlushedVaultIsDestroyed(t *testing.T) {
	g := newWindowVault(newSettler(true), nil)

	if !closeWindow(t.Context(), g, makeScreen().sight(), func(context.Context) bool {
		t.Error("a settled vault was waited on for an answer")
		return false
	}, func() { t.Error("a settled vault asked for the close again") }) {
		t.Fatal("a settled vault did not let the window go")
	}
}

// TestWindowIsHiddenBeforeFlushBegins. The window is hidden when the close is
// requested, and the pending writes complete while it is hidden.
func TestWindowIsHiddenBeforeFlushBegins(t *testing.T) {
	observed := makeScreen()
	begun := make(chan []string, 1)
	vault := newSettler(true)
	vault.onSettle = func() { begun <- observed.was() }
	g := newWindowVault(vault, nil)

	if !closeWindow(t.Context(), g, observed.sight(), func(context.Context) bool {
		t.Error("a settled vault was waited on for an answer")
		return false
	}, func() { t.Error("a settled vault asked for the close again") }) {
		t.Fatal("a settled vault did not let the window go")
	}

	select {
	case was := <-begun:
		if !slices.Equal(was, []string{"hide"}) {
			t.Errorf("the window was %v when the settling began", was)
		}
	default:
		t.Fatal("the vault was never settled")
	}
	if was := observed.was(); !slices.Equal(was, []string{"hide"}) {
		t.Errorf("the window that went was %v", was)
	}
}

// TestQuestionRestoresWindowAndBlocksQuit. A settle that ends with a pending
// prompt leaves the window visible for the user's response, and the application
// running.
func TestQuestionRestoresWindowAndBlocksQuit(t *testing.T) {
	observed := makeScreen()
	g := newWindowVault(newSettler(false), nil)

	quit := make(chan struct{}, 1)
	if requestQuit(g, observed.sight(), func() { quit <- struct{}{} }) {
		t.Fatal("the quit went before the vault settled")
	}

	select {
	case <-quit:
		t.Fatal("a question standing quit the application")
	case <-time.After(300 * time.Millisecond):
	}
	if was := observed.was(); !slices.Equal(was, []string{"hide", "show"}) {
		t.Errorf("the window a question was asked in was %v", was)
	}
}

// TestWindowTracker tracks window counts and identifies the last remaining window.
func TestWindowTracker(t *testing.T) {
	tracker := newWindowTracker()
	if tracker.getCount() != 0 {
		t.Errorf("expected 0 windows, got %d", tracker.getCount())
	}

	tracker.addWindow()
	if tracker.getCount() != 1 {
		t.Errorf("expected 1 window, got %d", tracker.getCount())
	}

	tracker.addWindow()
	if tracker.getCount() != 2 {
		t.Errorf("expected 2 windows, got %d", tracker.getCount())
	}

	if tracker.beginClose() {
		t.Error("beginClose should report false when another window remains")
	}
	tracker.finishClose(true)
	if tracker.getCount() != 1 {
		t.Errorf("expected 1 window, got %d", tracker.getCount())
	}
	if !tracker.beginClose() {
		t.Error("beginClose should report true for the last window")
	}
	tracker.finishClose(true)
	if tracker.getCount() != 0 {
		t.Errorf("expected 0 windows, got %d", tracker.getCount())
	}
}

func openWindows(count int) *windowTracker {
	tracker := newWindowTracker()
	for range count {
		tracker.addWindow()
	}
	return tracker
}

func noPrompt(t *testing.T) func(context.Context) bool {
	t.Helper()
	return func(context.Context) bool {
		t.Error("a written vault was waited on for an answer")
		return false
	}
}

func noRetry(t *testing.T) func() {
	t.Helper()
	return func() { t.Error("a written vault asked for the close again") }
}

func TestHandleWindowClosingSecondaryWindowFlushesFirst(t *testing.T) {
	tracker := openWindows(2)
	vault := newSettler(true)
	vault.until = make(chan struct{})
	g := newWindowVault(vault, vault)
	observed := makeScreen()

	closed := make(chan bool, 1)
	go func() {
		closed <- handleWindowClosing(t.Context(), tracker, g, observed.sight(), noPrompt(t), noRetry(t))
	}()

	select {
	case <-vault.begun:
	case answer := <-closed:
		t.Fatalf("the secondary window closed (%v) without writing its unsaved edits", answer)
	case <-time.After(5 * time.Second):
		t.Fatal("the secondary window close never wrote its unsaved edits")
	}
	select {
	case <-closed:
		t.Fatal("the secondary window closed before its unsaved edits were written")
	case <-time.After(50 * time.Millisecond):
	}
	close(vault.until)

	select {
	case answer := <-closed:
		if !answer {
			t.Fatal("the secondary window stayed open after its unsaved edits were written")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the secondary window never closed after its unsaved edits were written")
	}
	if was := observed.was(); !slices.Equal(was, []string{"hide"}) {
		t.Errorf("the secondary window was %v, want [hide]", was)
	}
	if tracker.count != 1 {
		t.Errorf("%d windows are counted open after the secondary window closed, want 1", tracker.count)
	}
}

func TestHandleWindowClosingSecondaryWindowStaysOpenOnConflict(t *testing.T) {
	tracker := openWindows(2)
	vault := newSettler(false)
	g := newWindowVault(vault, vault)
	observed := makeScreen()

	person := make(chan struct{})
	asked := make(chan struct{}, 1)
	reply := func(context.Context) bool {
		asked <- struct{}{}
		<-person
		return true
	}
	again := make(chan struct{}, 1)

	if handleWindowClosing(t.Context(), tracker, g, observed.sight(), reply, func() { again <- struct{}{} }) {
		t.Fatal("the secondary window closed with a conflict standing")
	}
	if was := observed.was(); !slices.Equal(was, []string{"hide", "show"}) {
		t.Errorf("the secondary window with a conflict was %v, want [hide show]", was)
	}
	if tracker.count != 2 {
		t.Errorf("%d windows are counted open while the secondary window shows a conflict, want 2", tracker.count)
	}

	select {
	case <-asked:
	case <-time.After(5 * time.Second):
		t.Fatal("the secondary window never showed the conflict prompt")
	}
	close(person)
	select {
	case <-again:
	case <-time.After(5 * time.Second):
		t.Fatal("the secondary window close was never asked for again after the conflict was answered")
	}
}

func TestRequestQuitAfterASecondaryWindowClosesFlushesTheRemainingWindows(t *testing.T) {
	tracker := openWindows(2)
	vault := newSettler(true, true)
	g := newWindowVault(vault, vault)

	if !handleWindowClosing(t.Context(), tracker, g, makeScreen().sight(), noPrompt(t), noRetry(t)) {
		t.Fatal("the secondary window stayed open after its unsaved edits were written")
	}

	quit := make(chan struct{}, 1)
	if requestQuit(g, makeScreen().sight(), func() { quit <- struct{}{} }) {
		t.Fatal("the quit went without writing the windows that are left")
	}
	select {
	case <-quit:
	case <-time.After(5 * time.Second):
		t.Fatal("the quit was never asked for again")
	}
	if vault.getSettledCount() != 2 {
		t.Errorf("the vault was written %d times for a secondary close and a quit, want 2", vault.getSettledCount())
	}
}

func TestHandleWindowClosingKeepsTheVaultOpenUntilTheLastWindow(t *testing.T) {
	tracker := openWindows(2)
	final, keepOpen := newSettler(true), newSettler(true)
	g := newWindowVault(final, keepOpen)

	if !handleWindowClosing(t.Context(), tracker, g, makeScreen().sight(), noPrompt(t), noRetry(t)) {
		t.Fatal("the secondary window stayed open after its unsaved edits were written")
	}
	if final.getSettledCount() != 0 || keepOpen.getSettledCount() != 1 {
		t.Fatalf("the secondary close closed the vault %d times and kept it open %d times, want 0 and 1", final.getSettledCount(), keepOpen.getSettledCount())
	}

	if !handleWindowClosing(t.Context(), tracker, g, makeScreen().sight(), noPrompt(t), noRetry(t)) {
		t.Fatal("the last window stayed open after its unsaved edits were written")
	}
	if final.getSettledCount() != 1 || keepOpen.getSettledCount() != 1 {
		t.Errorf("the last close closed the vault %d times and kept it open %d times in all, want 1 and 1", final.getSettledCount(), keepOpen.getSettledCount())
	}
	if tracker.getCount() != 0 {
		t.Errorf("got %d open windows after the last close, want 0", tracker.getCount())
	}
}

func TestHandleWindowClosingLastWindowStaysOpenOnConflict(t *testing.T) {
	tracker := openWindows(1)
	vault := newSettler(false)
	g := newWindowVault(vault, nil)
	observed := makeScreen()

	if handleWindowClosing(t.Context(), tracker, g, observed.sight(), func(context.Context) bool { return false }, noRetry(t)) {
		t.Fatal("the last window closed with a conflict standing")
	}
	if tracker.getCount() != 1 {
		t.Errorf("got %d open windows after canceled last close, want 1", tracker.getCount())
	}
}

func TestHandleWindowClosingConcurrentlyClosesLastWindowOnce(t *testing.T) {
	for range 10 {
		tracker := openWindows(2)
		final, keepOpen := newSettler(true, true), newSettler(true, true)
		keepOpenSignal := make(chan struct{}, 2)
		releaseKeepOpen := make(chan struct{})
		keepOpen.onSettle = func() { keepOpenSignal <- struct{}{} }
		keepOpen.until = releaseKeepOpen
		g := newWindowVault(final, keepOpen)

		start := make(chan struct{})
		results := make([]bool, 2)
		var wg sync.WaitGroup
		for i := range 2 {
			wg.Add(1)
			go func(index int) {
				defer wg.Done()
				<-start
				results[index] = handleWindowClosing(t.Context(), tracker, g, makeScreen().sight(), noPrompt(t), noRetry(t))
			}(i)
		}

		close(start)
		select {
		case <-keepOpenSignal:
		case <-time.After(5 * time.Second):
			close(releaseKeepOpen)
			t.Fatal("timed out waiting for secondary window close to begin flushing")
		}
		close(releaseKeepOpen)
		wg.Wait()

		if !results[0] || !results[1] {
			t.Fatalf("got close results %v, want [true true]", results)
		}
		if tracker.getCount() != 0 {
			t.Fatalf("got %d open windows, want 0", tracker.getCount())
		}
		if final.getSettledCount() != 1 || keepOpen.getSettledCount() != 1 {
			t.Fatalf("got %d full closes and %d keep-open closes, want 1 and 1", final.getSettledCount(), keepOpen.getSettledCount())
		}
	}
}

func TestHandleWindowClosingConcurrentlySkipsFinalCloseWhenSecondaryFails(t *testing.T) {
	tracker := openWindows(2)
	final := newSettler(true)
	keepOpen := newSettler(false, true)
	keepOpenSignal := make(chan struct{}, 2)
	releaseFirst := make(chan struct{})
	keepOpen.onSettle = func() { keepOpenSignal <- struct{}{} }
	keepOpen.until = releaseFirst
	g := newWindowVault(final, keepOpen)

	var firstResult, secondResult bool
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		firstResult = handleWindowClosing(t.Context(), tracker, g, makeScreen().sight(), func(context.Context) bool { return false }, noRetry(t))
	}()

	select {
	case <-keepOpenSignal:
	case <-time.After(5 * time.Second):
		close(releaseFirst)
		t.Fatal("timed out waiting for first window close to begin flushing")
	}

	go func() {
		defer wg.Done()
		secondResult = handleWindowClosing(t.Context(), tracker, g, makeScreen().sight(), noPrompt(t), noRetry(t))
	}()

	select {
	case <-final.begun:
		close(releaseFirst)
		t.Fatal("final close started while a secondary window close was still in flight")
	case <-time.After(50 * time.Millisecond):
	}

	close(releaseFirst)
	wg.Wait()

	if firstResult {
		t.Error("first window closed despite a failed keep-open flush")
	}
	if !secondResult {
		t.Error("second window stayed open after keep-open flush succeeded")
	}
	if tracker.getCount() != 1 {
		t.Errorf("got %d open windows, want 1", tracker.getCount())
	}
	if final.getSettledCount() != 0 {
		t.Errorf("got %d final closes while a window remained open, want 0", final.getSettledCount())
	}
	if keepOpen.getSettledCount() != 2 {
		t.Errorf("got %d keep-open closes, want 2", keepOpen.getSettledCount())
	}
	if g.CanQuit() {
		t.Error("vault was finalized while a window remained open")
	}
}

// contextVault flushes only while the context it is given is live.
type contextVault struct{}

func (contextVault) FlushPending(ctx context.Context) bool         { return ctx.Err() == nil }
func (contextVault) FlushPendingKeepOpen(ctx context.Context) bool { return ctx.Err() == nil }
func (contextVault) CanQuit() bool                                 { return false }

func TestWindowCloseFlushesAfterTheApplicationContextIsCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if !closeWindow(ctx, contextVault{}, makeScreen().sight(), func(context.Context) bool {
		t.Error("a flushed vault was waited on for an answer")
		return false
	}, noRetry(t)) {
		t.Fatal("the canceled application context stopped the flush of the closing window")
	}
}

func beginCloseIn(tracker *windowTracker) <-chan bool {
	isLast := make(chan bool, 1)
	go func() { isLast <- tracker.beginClose() }()
	return isLast
}

func isAnswered(isLast <-chan bool) (bool, bool) {
	synctest.Wait()
	select {
	case answer := <-isLast:
		return answer, true
	default:
		return false, false
	}
}

// Two windows closing at once: the second waits for the first, so that one of them is known to be the last.
func TestTheCloseOfTheOtherOfTwoWindowsWaitsForTheFirst(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tracker := openWindows(2)
		if tracker.beginClose() {
			t.Fatal("the first of two windows was taken for the last")
		}
		second := beginCloseIn(tracker)
		if _, answered := isAnswered(second); answered {
			t.Fatal("the second close went on while the first was still running")
		}

		tracker.finishClose(true)
		if isLast, answered := isAnswered(second); !answered || !isLast {
			t.Fatalf("the second close, after the first closed its window, answered %v (%v), want the last window", isLast, answered)
		}
	})
}

// Of three windows two may close at once: the third keeps the vault open whichever finishes first.
func TestTwoOfThreeWindowsCloseAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tracker := openWindows(3)
		if tracker.beginClose() {
			t.Fatal("the first of three windows was taken for the last")
		}
		if isLast, answered := isAnswered(beginCloseIn(tracker)); !answered || isLast {
			t.Fatalf("the second of three windows answered %v (%v), want at once and not the last", isLast, answered)
		}
	})
}

// A window opened while a close waits frees it: the closing window is no longer the last but one.
func TestAWindowOpenedWhileACloseWaitsFreesIt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		tracker := openWindows(2)
		tracker.beginClose()
		second := beginCloseIn(tracker)
		if _, answered := isAnswered(second); answered {
			t.Fatal("the second close went on while the first was still running")
		}

		tracker.addWindow()
		if isLast, answered := isAnswered(second); !answered || isLast {
			t.Fatalf("the waiting close answered %v (%v) after a window opened, want at once and not the last", isLast, answered)
		}
	})
}

// A close that finds no window counted, as one of a window the tracker never saw, leaves the count at none.
func TestTheCountOfOpenWindowsDoesNotFallBelowNone(t *testing.T) {
	tracker := newWindowTracker()
	tracker.beginClose()
	tracker.finishClose(true)
	if got := tracker.getCount(); got != 0 {
		t.Errorf("%d windows are counted open, want 0", got)
	}
	tracker.addWindow()
	if !tracker.beginClose() {
		t.Error("the one window opened after was not taken for the last")
	}
}
