package app

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"
)

// screen records the window going out of sight and returning to it.
type screen struct {
	mu     sync.Mutex
	events []string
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

// settler is a vault whose settle results a test supplies, and which records
// how many times it was called.
type settler struct {
	mu        sync.Mutex
	answers   []bool
	callCount int
	begun     chan struct{}
	until     chan struct{}
}

func newSettler(answers ...bool) *settler {
	return &settler{answers: answers, begun: make(chan struct{}, len(answers)+1)}
}

func (s *settler) settle(context.Context) bool {
	s.mu.Lock()
	target := s.until
	answer := true
	if s.callCount < len(s.answers) {
		answer = s.answers[s.callCount]
	}
	s.callCount++
	s.mu.Unlock()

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

// TestVaultFlush_RetriesAfterCanceledClose. A settling that ends with a question
// standing leaves the window where it is, and every later ask settles the vault
// again.
func TestVaultFlush_RetriesAfterCanceledClose(t *testing.T) {
	vault := newSettler(false, false, true)
	g := &vaultFlush{flush: vault.settle}

	if g.flushVault(t.Context()) {
		t.Fatal("a question standing let the window go")
	}
	if g.isFlushed() {
		t.Error("a called-off close left the vault settled")
	}
	if g.flushVault(t.Context()) {
		t.Fatal("the second ask let the window go with a question standing")
	}
	if !g.flushVault(t.Context()) {
		t.Fatal("the ask after the question was answered did not let the window go")
	}
	if !g.isFlushed() {
		t.Error("the vault settled and does not say so")
	}
	if vault.getSettledCount() != 3 {
		t.Errorf("the vault was settled %d times", vault.getSettledCount())
	}
}

// TestASecondQuitStillFlushes. A vault that settled is not settled again; one
// that did not is, and that is what writes what a page holds.
func TestASecondQuitStillFlushes(t *testing.T) {
	vault := newSettler(false, true)
	g := &vaultFlush{flush: vault.settle}

	g.flushVault(t.Context())
	if !g.flushVault(t.Context()) {
		t.Fatal("the second quit did not settle the vault")
	}
	if vault.getSettledCount() != 2 {
		t.Fatalf("the vault was settled %d times", vault.getSettledCount())
	}

	// Settled, and asking again costs nothing.
	if !g.flushVault(t.Context()) {
		t.Error("a settled vault answered that it had not")
	}
	if !g.isFlushed() {
		t.Error("a settled vault answered that it was not flushed")
	}
	if vault.getSettledCount() != 2 {
		t.Errorf("a settled vault was settled again, %d times in all", vault.getSettledCount())
	}
}

// TestConcurrentFlushesShareOneRun. The window's hook and a quit request from
// elsewhere both wait, and the vault settles once for both.
func TestConcurrentFlushesShareOneRun(t *testing.T) {
	vault := newSettler(true)
	vault.until = make(chan struct{})
	g := &vaultFlush{flush: vault.settle}

	answers := make(chan bool, 2)
	for range 2 {
		go func() { answers <- g.flushVault(t.Context()) }()
	}

	select {
	case <-vault.begun:
	case <-time.After(5 * time.Second):
		t.Fatal("the vault was never settled")
	}
	select {
	case <-vault.begun:
		t.Fatal("a second flush started while the first was still running")
	case <-time.After(20 * time.Millisecond):
	}
	close(vault.until)

	for range 2 {
		select {
		case answer := <-answers:
			if !answer {
				t.Error("unexpected unsettled notification")
			}
		case <-time.After(5 * time.Second):
			t.Fatal("a waiter was never answered")
		}
	}
	if vault.getSettledCount() != 1 {
		t.Errorf("the vault was settled %d times", vault.getSettledCount())
	}
}

// TestRequestQuit_WaitsWhileQuestionPending. The goroutine remaining after a quit
// may only cancel the quit: the user is responding to a prompt, and the
// application must not exit while it is open.
func TestRequestQuit_WaitsWhileQuestionPending(t *testing.T) {
	vault := newSettler(false)
	g := &vaultFlush{flush: vault.settle}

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
	g := &vaultFlush{flush: vault.settle}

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
	g := &vaultFlush{flush: vault.settle}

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
	g := &vaultFlush{flush: vault.settle}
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
	g := &vaultFlush{flush: newSettler(true).settle}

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
	g := &vaultFlush{flush: func(context.Context) bool {
		begun <- observed.was()
		return true
	}}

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
	g := &vaultFlush{flush: newSettler(false).settle}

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
	if tracker.count != 0 {
		t.Errorf("expected 0 windows, got %d", tracker.count)
	}

	tracker.addWindow()
	if tracker.count != 1 {
		t.Errorf("expected 1 window, got %d", tracker.count)
	}

	tracker.addWindow()
	if tracker.count != 2 {
		t.Errorf("expected 2 windows, got %d", tracker.count)
	}

	tracker = newWindowTracker()
	tracker.addWindow()
	tracker.addWindow()
	if !tracker.closeSecondaryWindow() {
		t.Error("closeSecondaryWindow should succeed when more than one window remains")
	}
	if tracker.count != 1 {
		t.Errorf("expected 1 window, got %d", tracker.count)
	}
	if tracker.closeSecondaryWindow() {
		t.Error("closeSecondaryWindow should report false for the last window")
	}
	if tracker.count != 1 {
		t.Errorf("expected window count to remain 1, got %d", tracker.count)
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
	g := &vaultFlush{flush: vault.settle, flushKeepOpen: vault.settle}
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

func TestHandleWindowClosingMainWindowFlushesWhileASecondaryWindowIsOpen(t *testing.T) {
	tracker := openWindows(2)
	vault := newSettler(true, true)
	g := &vaultFlush{flush: vault.settle, flushKeepOpen: vault.settle}

	if !handleWindowClosing(t.Context(), tracker, g, makeScreen().sight(), noPrompt(t), noRetry(t)) {
		t.Fatal("the main window stayed open after its unsaved edits were written")
	}
	if vault.getSettledCount() != 1 {
		t.Fatalf("closing the main window with a secondary window open wrote the vault %d times, want 1", vault.getSettledCount())
	}
	if g.isFlushed() {
		t.Error("closing the main window marked the vault finally written while a secondary window is still open")
	}

	if !handleWindowClosing(t.Context(), tracker, g, makeScreen().sight(), noPrompt(t), noRetry(t)) {
		t.Fatal("the last window stayed open after its unsaved edits were written")
	}
	if vault.getSettledCount() != 2 {
		t.Errorf("closing the last window wrote the vault %d times in all, want 2", vault.getSettledCount())
	}
}

func TestHandleWindowClosingSecondaryWindowStaysOpenOnConflict(t *testing.T) {
	tracker := openWindows(2)
	vault := newSettler(false)
	g := &vaultFlush{flush: vault.settle, flushKeepOpen: vault.settle}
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
	g := &vaultFlush{flush: vault.settle, flushKeepOpen: vault.settle}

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
	g := &vaultFlush{flush: final.settle, flushKeepOpen: keepOpen.settle}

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
}

func TestAQuitDuringASecondaryCloseClosesTheVaultAfterIt(t *testing.T) {
	final, keepOpen := newSettler(true), newSettler(true)
	keepOpen.until = make(chan struct{})
	g := &vaultFlush{flush: final.settle, flushKeepOpen: keepOpen.settle}

	answers := make(chan bool, 2)
	go func() { answers <- g.flushWindow(t.Context()) }()
	select {
	case <-keepOpen.begun:
	case <-time.After(5 * time.Second):
		t.Fatal("the secondary close never flushed")
	}
	go func() { answers <- g.flushVault(t.Context()) }()
	close(keepOpen.until)

	for range 2 {
		select {
		case answer := <-answers:
			if !answer {
				t.Fatal("a flush with nothing standing answered false")
			}
		case <-time.After(5 * time.Second):
			t.Fatal("a flush never answered")
		}
	}
	if final.getSettledCount() != 1 || !g.isFlushed() {
		t.Errorf("the quit closed the vault %d times and the vault is flushed %v, want once and true", final.getSettledCount(), g.isFlushed())
	}
}
