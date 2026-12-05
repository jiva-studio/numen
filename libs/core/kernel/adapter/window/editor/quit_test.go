package editor_test

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/windowlifecycle"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

// openReadWindow opens the window and waits for its first read of the vault. That read ends by deleting the
// temporary copies that unfinished saves left, under the locks of the installation. The writers of this
// fixture have locks of their own, so a write that starts before the read has ended can lose its copy to the
// sweep.
func openReadWindow(t *testing.T, hold *held, notes map[string]string) *going {
	t.Helper()
	f := openWindow(t, hold, notes)
	f.read(t)
	return f
}

// TestAWriteInFlightAtTheQuitLandsBeforeTheDatabaseCloses. The window may not
// take the vault away from a write that is already on its way to it.
func TestAWriteInFlightAtTheQuitLandsBeforeTheDatabaseCloses(t *testing.T) {
	hold := newBlockedWriter()
	f := openReadWindow(t, hold, map[string]string{"Note.md": "---\ntitle: Note\n---\n\n# Note\n"})
	defer hold.release()

	writing := make(chan error, 1)
	go func() {
		_, err := f.client.WriteNote(t.Context(), connect.NewRequest(&v1.WriteNoteRequest{
			Path: "Note.md",
			Body: "the last thing the person typed\n",
		}))
		writing <- err
	}()

	// The write has reached the vault and is held there, so from here on it is
	// a write the quit must not close the database underneath.
	select {
	case <-hold.begun:
	case <-time.After(5 * time.Second):
		t.Fatal("the write never reached the vault")
	}

	shutCh := make(chan struct{})
	go func() {
		defer close(shutCh)
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		f.installation.FlushPending(ctx)
		if err := f.installation.Close(); err != nil {
			t.Error(err)
		}
		f.order.record("closed")
	}()

	select {
	case <-shutCh:
		t.Fatal("the quit closed the database with a write in the air")
	case <-time.After(300 * time.Millisecond):
	}

	hold.release()

	select {
	case <-shutCh:
	case <-time.After(5 * time.Second):
		t.Fatal("the quit never finished")
	}
	if err := <-writing; err != nil {
		t.Fatalf("the write failed: %v", err)
	}

	if got := f.order.getAll(); len(got) != 2 || got[0] != "wrote Note.md" || got[1] != "closed" {
		t.Errorf("the quit went %v", got)
	}
	body, err := os.ReadFile(filepath.Join(f.root, "Note.md"))
	if err != nil {
		t.Fatal(err)
	}
	if want := "the last thing the person typed\n"; !hasBody(string(body), want) {
		t.Errorf("the note holds %q", string(body))
	}
}

// TestQuit_WaitsForPageFlush covers the pending write, which is a buffer in the
// webview: the quit requests the flush and does not proceed until it has
// landed.
func TestQuit_WaitsForPageFlush(t *testing.T) {
	f := openReadWindow(t, nil, map[string]string{"Note.md": "---\ntitle: Note\n---\n\n# Note\n"})

	listening, hangUp := context.WithCancel(t.Context())
	defer hangUp()

	stream, err := f.canvas.WatchWindowClose(listening, connect.NewRequest(&v1.WatchWindowCloseRequest{WindowId: windowlifecycle.Editor}))
	if err != nil {
		t.Fatal(err)
	}
	defer testsupport.Close(t, stream)

	// The stream opens by delivering the token.
	if !stream.Receive() {
		t.Fatalf("the stream never opened: %v", stream.Err())
	}
	if stream.Msg().GetIsFlushRequired() {
		t.Fatal("the stream opened by asking for a flush")
	}

	flushed := make(chan struct{})
	go func() {
		defer close(flushed)
		for stream.Receive() {
			if !stream.Msg().GetIsFlushRequired() {
				continue
			}
			// Page behavior: it writes the content only it holds, then reports
			// the write.
			time.Sleep(200 * time.Millisecond)
			if _, err := f.client.WriteNote(t.Context(), connect.NewRequest(&v1.WriteNoteRequest{
				Path: "Note.md",
				Body: "typed and never saved\n",
			})); err != nil {
				t.Error(err)
				return
			}
			if _, err := f.canvas.ReportPendingWork(t.Context(), connect.NewRequest(&v1.ReportPendingWorkRequest{
				WindowId: windowlifecycle.Editor,
				Token:    stream.Msg().GetToken(),
				Result:   v1.FlushResult_FLUSH_RESULT_WRITTEN,
			})); err != nil {
				t.Error(err)
			}
			return
		}
	}()

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	f.installation.FlushPending(ctx)
	f.order.record("settled")

	select {
	case <-flushed:
	case <-time.After(5 * time.Second):
		t.Fatal("the page never answered")
	}

	if got := f.order.getAll(); len(got) != 2 || got[0] != "wrote Note.md" || got[1] != "settled" {
		t.Errorf("the quit went %v", got)
	}

	if err := f.installation.Close(); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(filepath.Join(f.root, "Note.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !hasBody(string(body), "typed and never saved\n") {
		t.Errorf("the note holds %q", string(body))
	}
}

// TestAPageThatNeverAnswersDoesNotHoldTheQuitPastTheBound. A webview whose
// go gets it.
func TestAPageThatNeverAnswersDoesNotHoldTheQuitPastTheBound(t *testing.T) {
	f := openWindow(t, nil, map[string]string{"Note.md": "---\ntitle: Note\n---\n\n# Note\n"})
	testsupport.CloseAfter(t, f.installation)

	listening, hangUp := context.WithCancel(t.Context())
	defer hangUp()

	stream, err := f.canvas.WatchWindowClose(listening, connect.NewRequest(&v1.WatchWindowCloseRequest{WindowId: windowlifecycle.Editor}))
	if err != nil {
		t.Fatal(err)
	}
	defer testsupport.Close(t, stream)

	if !stream.Receive() {
		t.Fatalf("the stream never opened: %v", stream.Err())
	}

	// The page is listening and will say nothing at all.
	linked := 400 * time.Millisecond
	began := testsupport.GetMachine().Now()
	ctx, cancel := context.WithTimeout(t.Context(), linked)
	defer cancel()

	if !f.installation.FlushPending(ctx) {
		t.Fatal("the vault never settled")
	}
	took := testsupport.GetMachine().Now().Sub(began)

	if took < linked {
		t.Errorf("the quit gave the page %v of the %v it is unembedded", took, linked)
	}
	if took > 3*linked {
		t.Errorf("a page that never answered held the quit for %v", took)
	}
}

func hasBody(file, body string) bool {
	return len(file) >= len(body) && file[len(file)-len(body):] == body
}

// speaking is a page that handles the quit event as the window's page does,
// answering each request with the result a test configured.
type speaking struct {
	f        *going
	token    string
	question chan string
	hangUp   context.CancelFunc

	mu       sync.Mutex
	failures []error
}

func openQuitStream(t *testing.T, f *going) *speaking {
	t.Helper()

	ctx, hangUp := context.WithCancel(t.Context())
	stream, err := f.canvas.WatchWindowClose(ctx, connect.NewRequest(&v1.WatchWindowCloseRequest{WindowId: windowlifecycle.Editor}))
	if err != nil {
		hangUp()
		t.Fatal(err)
	}
	if !stream.Receive() {
		hangUp()
		t.Fatalf("the stream never opened: %v", stream.Err())
	}
	if stream.Msg().GetIsFlushRequired() {
		hangUp()
		t.Fatal("the stream opened by asking for a flush")
	}

	p := &speaking{f: f, token: stream.Msg().GetToken(), question: make(chan string, 8), hangUp: hangUp}
	go func() {
		defer close(p.question)
		defer testsupport.Close(t, stream)
		for stream.Receive() {
			if stream.Msg().GetIsFlushRequired() {
				p.question <- stream.Msg().GetToken()
			}
		}
	}()
	t.Cleanup(func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		for _, err := range p.failures {
			t.Errorf("report flush: %v", err)
		}
	})
	t.Cleanup(hangUp)
	return p
}

func (p *speaking) answerFlushes(handler func(token string) v1.FlushResult) {
	go func() {
		for token := range p.question {
			p.sendFlush(token, handler(token))
		}
	}()
}

func (p *speaking) sendFlush(token string, response v1.FlushResult) {
	_, err := p.f.canvas.ReportPendingWork(context.Background(), connect.NewRequest(&v1.ReportPendingWorkRequest{
		WindowId: windowlifecycle.Editor,
		Token:    token,
		Result:   response,
	}))
	if err != nil {
		p.mu.Lock()
		p.failures = append(p.failures, err)
		p.mu.Unlock()
	}
}

func (p *speaking) endStream(t *testing.T) {
	t.Helper()

	p.hangUp()
	select {
	case <-p.question:
	case <-time.After(5 * time.Second):
		t.Fatal("the stream never ended")
	}
	// The stream ends at both ends, and what the application makes of it
	// happens on the thread that was serving it.
	time.Sleep(200 * time.Millisecond)
}

// TestAPageWithAQuestionStandingDoesNotLetTheWindowGo covers a page that
// reports a pending question: the text exists only in that buffer, and the user
// decides where it goes.
func TestAPageWithAQuestionActiveDoesNotLetTheWindowGo(t *testing.T) {
	f := openReadWindow(t, nil, map[string]string{"Note.md": "---\ntitle: Note\n---\n\n# Note\n"})
	testsupport.CloseAfter(t, f.installation)

	page := openQuitStream(t, f)
	page.answerFlushes(func(string) v1.FlushResult { return v1.FlushResult_FLUSH_RESULT_UNSAVED })

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	began := testsupport.GetMachine().Now()
	if f.installation.FlushPending(ctx) {
		t.Fatal("the vault settled with a question standing")
	}
	if took := testsupport.GetMachine().Now().Sub(began); took > 5*time.Second {
		t.Errorf("a page that had answered was waited on for %v", took)
	}

	// The vault is unchanged: the user resumes work and subsequent writes must
	// land.
	if _, err := f.client.WriteNote(t.Context(), connect.NewRequest(&v1.WriteNoteRequest{
		Path: "Note.md",
		Body: "written after the question was raised\n",
	})); err != nil {
		t.Fatalf("the door was shut on a vault nobody is leaving: %v", err)
	}
	body, err := os.ReadFile(filepath.Join(f.root, "Note.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !hasBody(string(body), "written after the question was raised\n") {
		t.Errorf("the note holds %q", string(body))
	}
}

func TestFlushPending_ClosesAfterPromptsResolved(t *testing.T) {
	f := openWindow(t, nil, map[string]string{"Note.md": "---\ntitle: Note\n---\n\n# Note\n"})
	testsupport.CloseAfter(t, f.installation)

	page := openQuitStream(t, f)
	page.answerFlushes(func(string) v1.FlushResult { return v1.FlushResult_FLUSH_RESULT_UNSAVED })

	asking, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	if f.installation.FlushPending(asking) {
		t.Fatal("the vault settled with a question standing")
	}

	// A canceled close waits for the user's answer, and that wait is not
	// bounded by the timeout.
	reply := make(chan bool, 1)
	go func() { reply <- f.installation.WaitForFlush(t.Context()) }()

	select {
	case <-reply:
		t.Fatal("the window was let go before the person answered")
	case <-time.After(300 * time.Millisecond):
	}

	// The user has answered every question and the page has no pending content.
	page.sendFlush(page.token, v1.FlushResult_FLUSH_RESULT_WRITTEN)

	select {
	case let := <-reply:
		if !let {
			t.Fatal("the page has nothing left and the window was not let go")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the window was never let go")
	}
}

// TestACloseCalledOffAsksThePageAgain. A second quit is a second ask, and what
// the page holds is written for it.
func TestACloseCalledOffAsksThePageAgain(t *testing.T) {
	f := openReadWindow(t, nil, map[string]string{"Note.md": "---\ntitle: Note\n---\n\n# Note\n"})
	testsupport.CloseAfter(t, f.installation)

	page := openQuitStream(t, f)
	asks := 0
	page.answerFlushes(func(_ string) v1.FlushResult {
		asks++
		if asks == 1 {
			return v1.FlushResult_FLUSH_RESULT_UNSAVED
		}
		// Page behavior after the user has chosen what happens to the text.
		if _, err := f.client.WriteNote(t.Context(), connect.NewRequest(&v1.WriteNoteRequest{
			Path: "Note.md",
			Body: "typed and never saved\n",
		})); err != nil {
			return v1.FlushResult_FLUSH_RESULT_UNSAVED
		}
		return v1.FlushResult_FLUSH_RESULT_WRITTEN
	})

	first, cancelFirst := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancelFirst()
	if f.installation.FlushPending(first) {
		t.Fatal("the vault settled with a question standing")
	}

	second, cancelSecond := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancelSecond()
	if !f.installation.FlushPending(second) {
		t.Fatal("the second quit did not settle the vault")
	}

	if got := f.order.getAll(); len(got) != 1 || got[0] != "wrote Note.md" {
		t.Errorf("the quit went %v", got)
	}
	body, err := os.ReadFile(filepath.Join(f.root, "Note.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !hasBody(string(body), "typed and never saved\n") {
		t.Errorf("the note holds %q", string(body))
	}
}

// TestAPageThatGoesWithAQuestionStandingIsWaitedForAndThenLeftBehind covers a
// stream that ends while a question is pending. A closed stream is not an
// answer, so the window waits for the page up to the timeout and then proceeds.
func TestFlushPending_BoundsWaitForDepartedPageWithQuestion(t *testing.T) {
	f := openWindow(t, nil, map[string]string{"Note.md": "---\ntitle: Note\n---\n\n# Note\n"})
	testsupport.CloseAfter(t, f.installation)

	page := openQuitStream(t, f)
	page.answerFlushes(func(string) v1.FlushResult { return v1.FlushResult_FLUSH_RESULT_UNSAVED })

	asking, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	if f.installation.FlushPending(asking) {
		t.Fatal("the vault settled with a question standing")
	}
	page.endStream(t)

	linked := 400 * time.Millisecond
	began := testsupport.GetMachine().Now()
	ctx, endsAt := context.WithTimeout(t.Context(), linked)
	defer endsAt()

	if !f.installation.FlushPending(ctx) {
		t.Fatal("the vault never settled after the page went")
	}
	took := testsupport.GetMachine().Now().Sub(began)

	if took < linked {
		t.Errorf("the quit gave the page %v of the %v it is unembedded", took, linked)
	}
	if took > 3*linked {
		t.Errorf("a page that went held the quit for %v", took)
	}
}

// TestAPageThatComesBackRaisesItsQuestionAgain. The client is back after a
// second under a token of its own, and the text it holds is still its own.
func TestAPageThatReachesBackRaisesItsQuestionAgain(t *testing.T) {
	f := openWindow(t, nil, map[string]string{"Note.md": "---\ntitle: Note\n---\n\n# Note\n"})
	testsupport.CloseAfter(t, f.installation)

	first := openQuitStream(t, f)
	first.answerFlushes(func(string) v1.FlushResult { return v1.FlushResult_FLUSH_RESULT_UNSAVED })

	asking, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	if f.installation.FlushPending(asking) {
		t.Fatal("the vault settled with a question standing")
	}
	first.endStream(t)

	back := openQuitStream(t, f)
	if back.token == first.token {
		t.Fatalf("the page that came back listens under the token that went, %q", back.token)
	}
	back.answerFlushes(func(string) v1.FlushResult { return v1.FlushResult_FLUSH_RESULT_UNSAVED })

	again, cancelAgain := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancelAgain()
	if f.installation.FlushPending(again) {
		t.Fatal("the vault settled with the question raised again")
	}
}
