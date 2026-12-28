package lifecycle

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	sessiondomain "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/finalpass"
)

type stubPass struct {
	mu      sync.Mutex
	calls   []domain.VaultID
	execute func(ctx context.Context, id domain.VaultID) error
}

func (p *stubPass) Flush(ctx context.Context, id domain.VaultID) error {
	p.mu.Lock()
	p.calls = append(p.calls, id)
	fn := p.execute
	p.mu.Unlock()
	if fn != nil {
		return fn(ctx, id)
	}
	return nil
}

func (p *stubPass) getCalls() []domain.VaultID {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.calls)
}

type stubLoop struct {
	mu      sync.Mutex
	starts  int
	execute func(ctx context.Context) error
}

func (l *stubLoop) Execute(ctx context.Context) error {
	l.mu.Lock()
	l.starts++
	fn := l.execute
	l.mu.Unlock()
	if fn != nil {
		return fn(ctx)
	}
	<-ctx.Done()
	return ctx.Err()
}

func (l *stubLoop) countStarts() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.starts
}

type stubHost struct {
	vaults []domain.Vault
	err    error
	calls  int
}

func (h *stubHost) GetVaults(context.Context) ([]domain.Vault, error) {
	h.calls++
	if h.err != nil {
		return nil, h.err
	}
	return slices.Clone(h.vaults), nil
}

func (h *stubHost) GetFiles(domain.VaultID) ports.Files         { return nil }
func (h *stubHost) GetAbsent(domain.VaultID) ports.Absent       { return nil }
func (h *stubHost) GetTransfers(domain.VaultID) ports.Transfers { return nil }
func (h *stubHost) Store(domain.VaultID) ports.Store            { return nil }

type stubLinks struct {
	links map[domain.VaultID]vaultlink.Link
	errs  map[domain.VaultID]error
}

func (l *stubLinks) ReadLink(_ context.Context, id domain.VaultID) (vaultlink.Link, error) {
	if err, ok := l.errs[id]; ok {
		return vaultlink.Link{}, err
	}
	link, ok := l.links[id]
	if !ok {
		return vaultlink.Link{}, vaultlink.ErrNotConnected
	}
	return link, nil
}

func (l *stubLinks) WriteLink(context.Context, domain.VaultID, vaultlink.Link) error { return nil }
func (l *stubLinks) UpdateLink(context.Context, domain.VaultID, func(*vaultlink.Link) error) error {
	return nil
}

type stubClock struct {
	waitFn func(ctx context.Context, d time.Duration) error
}

func (c *stubClock) Now() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) }

func (c *stubClock) Wait(ctx context.Context, d time.Duration) error {
	if c.waitFn != nil {
		return c.waitFn(ctx, d)
	}
	<-ctx.Done()
	return ctx.Err()
}

type reports struct {
	mu    sync.Mutex
	names []string
}

func (r *reports) report(name string, _ error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.names = append(r.names, name)
}

func (r *reports) getNames() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.names)
}

func newUnitLifecycle(pass *stubPass, loops map[string]Loop, h *stubHost, links *stubLinks, clock *stubClock, isUnreachable func(error) bool) *Lifecycle {
	if isUnreachable == nil {
		isUnreachable = func(error) bool { return false }
	}
	return NewLifecycle(Deps{
		Loops:         loops,
		FinalPass:     finalpass.NewFinalPass(finalpass.Deps{Pass: pass, Host: h, State: links, Clock: clock, IsUnreachable: isUnreachable}),
		IsUnreachable: isUnreachable,
		Report:        nil,
	})
}

func newIdleLifecycle(h *stubHost, links *stubLinks, clock *stubClock, loops ...*stubLoop) *Lifecycle {
	named := map[string]Loop{}
	for i, loop := range loops {
		named[string(rune('a'+i))] = loop
	}
	return newUnitLifecycle(&stubPass{}, named, h, links, clock, nil)
}

func TestLifecycle_ResumeStartsEveryLoopOnceAndKeepsThemPastTheContextOfTheCall(t *testing.T) {
	t.Parallel()
	errLoop := errors.New("loop failure")
	errCustomUnreachable := errors.New("custom unreachable")
	ended := map[string]error{"sync": sessiondomain.ErrUnreachable, "watch": errCustomUnreachable, "sign-in": errLoop}
	started := map[string]chan struct{}{}
	stopped := map[string]chan error{}
	loops := map[string]*stubLoop{}
	for name, err := range ended {
		started[name], stopped[name] = make(chan struct{}, 2), make(chan error, 2)
		loops[name] = &stubLoop{execute: func(ctx context.Context) error {
			started[name] <- struct{}{}
			<-ctx.Done()
			stopped[name] <- ctx.Err()
			return err
		}}
	}
	named := map[string]Loop{}
	for name, loop := range loops {
		named[name] = loop
	}
	life := newUnitLifecycle(&stubPass{}, named, &stubHost{}, &stubLinks{}, &stubClock{}, func(err error) bool {
		return errors.Is(err, errCustomUnreachable)
	})

	callerCtx, cancelCaller := context.WithCancel(t.Context())
	if err := life.Resume(callerCtx); err != nil {
		t.Fatalf("Resume: %v", err)
	}
	for name := range loops {
		<-started[name]
	}
	cancelCaller()
	if err := life.Resume(t.Context()); err != nil {
		t.Fatalf("second Resume: %v", err)
	}
	for name := range loops {
		select {
		case err := <-stopped[name]:
			t.Fatalf("loop %s stopped when the context of the call ended: %v", name, err)
		default:
		}
	}

	err := life.Suspend(t.Context())
	if !errors.Is(err, errLoop) {
		t.Errorf("Suspend err = %v, want errLoop", err)
	}
	if errors.Is(err, errCustomUnreachable) || errors.Is(err, sessiondomain.ErrUnreachable) {
		t.Errorf("Suspend err = %v, must not include unreachable errors", err)
	}
	for name := range loops {
		if ctxErr := <-stopped[name]; !errors.Is(ctxErr, context.Canceled) {
			t.Errorf("loop %s context after Suspend = %v, want context.Canceled", name, ctxErr)
		}
	}
	// Suspend returns after every loop that was started has run, so the count is final here.
	for name, loop := range loops {
		if loop.countStarts() != 1 {
			t.Errorf("loop %s started %d times by two calls, want 1", name, loop.countStarts())
		}
	}

	if err := life.Resume(t.Context()); err != nil {
		t.Fatalf("Resume after Suspend: %v", err)
	}
	for name, loop := range loops {
		<-started[name]
		if loop.countStarts() != 2 {
			t.Errorf("loop %s started %d times after the second Resume, want 2", name, loop.countStarts())
		}
	}
	if err := life.Close(); !errors.Is(err, errLoop) {
		t.Errorf("Close err = %v, want errLoop", err)
	}
}

func TestLifecycle_ReportsALoopThatEndsWhileItIsToRun(t *testing.T) {
	t.Parallel()
	got := &reports{}
	early := &stubLoop{execute: func(context.Context) error { return errors.New("the stream refused") }}
	steady := &stubLoop{}
	life := NewLifecycle(Deps{
		Loops: map[string]Loop{"watch": early, "sync": steady}, IsUnreachable: func(error) bool { return false }, Report: got.report,
		FinalPass: finalpass.NewFinalPass(finalpass.Deps{Pass: &stubPass{}, Host: &stubHost{}, State: &stubLinks{}, Clock: &stubClock{}, IsUnreachable: func(error) bool { return false }}),
	})
	if err := life.Resume(t.Context()); err != nil {
		t.Fatal(err)
	}
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
	deadline := time.After(5 * time.Second)
	for len(got.getNames()) == 0 {
		select {
		case <-ticker.C:
		case <-deadline:
			t.Fatal("the failed loop was not reported in time")
		}
	}

	if err := life.Close(); err == nil {
		t.Error("Close returned nil, want the error of the loop that ended")
	}
	if names := got.getNames(); !slices.Equal(names, []string{"watch"}) {
		t.Errorf("reported loops = %v, want only [watch]: a loop stopped by Close is not reported", names)
	}
}

func TestLifecycle_ExecuteRunsTheLoopsUntilItsContextEnds(t *testing.T) {
	t.Parallel()
	loop := &stubLoop{}
	life := newIdleLifecycle(&stubHost{}, &stubLinks{}, &stubClock{}, loop)
	ctx, stop := context.WithCancel(t.Context())
	ended := make(chan error, 1)

	go func() { ended <- life.Execute(ctx) }()
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
	deadline := time.After(5 * time.Second)
	for loop.countStarts() == 0 {
		select {
		case <-ticker.C:
		case <-deadline:
			t.Fatal("the loop never started")
		}
	}
	stop()

	if err := <-ended; !errors.Is(err, context.Canceled) {
		t.Errorf("Execute returned %v, want context.Canceled", err)
	}
	if err := life.Resume(t.Context()); err != nil {
		t.Fatal(err)
	}
	if loop.countStarts() != 1 {
		t.Errorf("a Resume after the session ended started the loop again: %d starts", loop.countStarts())
	}
}

func TestLifecycle_CloseStopsWithoutFlushAndBlocksFutureCalls(t *testing.T) {
	t.Parallel()
	errLoop := errors.New("loop failure")
	errStream := errors.New("stream failure")
	pass := &stubPass{}
	loop := &stubLoop{execute: func(ctx context.Context) error { <-ctx.Done(); return errLoop }}
	stream := &stubLoop{execute: func(ctx context.Context) error { <-ctx.Done(); return errStream }}
	h := &stubHost{vaults: []domain.Vault{{ID: "v1"}}}
	links := &stubLinks{links: map[domain.VaultID]vaultlink.Link{"v1": {RemoteVaultID: "0102"}}}
	life := newUnitLifecycle(pass, map[string]Loop{"sync": loop, "watch": stream}, h, links, &stubClock{}, nil)

	idleLife := newIdleLifecycle(h, links, &stubClock{}, &stubLoop{})
	if err := idleLife.Close(); err != nil {
		t.Fatalf("Close when idle: %v", err)
	}
	if err := idleLife.Suspend(t.Context()); err != nil {
		t.Fatalf("Suspend after Close: %v", err)
	}
	if h.calls != 0 {
		t.Errorf("GetVaults calls after Close+Suspend = %d, want 0", h.calls)
	}

	if err := life.Resume(t.Context()); err != nil {
		t.Fatalf("Resume: %v", err)
	}
	err := life.Close()
	if !errors.Is(err, errLoop) || !errors.Is(err, errStream) {
		t.Errorf("Close err = %v, want both errLoop and errStream", err)
	}
	if h.calls != 0 || len(pass.getCalls()) != 0 {
		t.Errorf("Close flushed: hostCalls=%d passCalls=%v, want 0", h.calls, pass.getCalls())
	}

	if err := life.Resume(t.Context()); err != nil {
		t.Fatalf("Resume after Close: %v", err)
	}
	if loop.countStarts() != 1 || stream.countStarts() != 1 {
		t.Errorf("Resume after Close started the loops: (%d, %d)", loop.countStarts(), stream.countStarts())
	}
	if err := life.Suspend(t.Context()); err != nil {
		t.Fatalf("Suspend after Close: %v", err)
	}
	if h.calls != 0 {
		t.Errorf("Suspend after Close called GetVaults %d times, want 0", h.calls)
	}
}

func TestLifecycle_SuspendFlushFiltersConnectedVaultsAndJoinsFailures(t *testing.T) {
	t.Parallel()
	errPass := errors.New("pass failed")
	errClock := errors.New("clock failed")
	errCustomUnreachable := errors.New("offline")

	pass := &stubPass{
		execute: func(ctx context.Context, id domain.VaultID) error {
			if ctx.Err() != nil {
				return errors.New("flush context was unexpectedly canceled")
			}
			switch id {
			case "v1":
				return errPass
			case "v2":
				return sessiondomain.ErrUnreachable
			case "v3":
				return errCustomUnreachable
			default:
				return nil
			}
		},
	}
	h := &stubHost{
		vaults: []domain.Vault{
			{ID: "v1"},
			{ID: "v-unlinked"},
			{ID: "v2"},
			{ID: "v3"},
		},
	}
	links := &stubLinks{
		links: map[domain.VaultID]vaultlink.Link{
			"v1": {RemoteVaultID: "01"},
			"v2": {RemoteVaultID: "02"},
		},
		errs: map[domain.VaultID]error{
			"v3": errors.New("read link transient"),
		},
	}
	var gotGrace time.Duration
	clock := &stubClock{
		waitFn: func(ctx context.Context, d time.Duration) error {
			gotGrace = d
			<-ctx.Done()
			return errClock
		},
	}
	life := newUnitLifecycle(pass, map[string]Loop{"sync": &stubLoop{}}, h, links, clock, func(err error) bool {
		return errors.Is(err, errCustomUnreachable)
	})

	// Pass an already-canceled context to Suspend: flush must still run via WithoutCancel.
	canceledCtx, cancel := context.WithCancel(t.Context())
	cancel()
	err := life.Suspend(canceledCtx)
	if !errors.Is(err, errPass) || !errors.Is(err, errClock) {
		t.Errorf("Suspend err = %v, want both errPass and errClock", err)
	}
	if errors.Is(err, sessiondomain.ErrUnreachable) || errors.Is(err, errCustomUnreachable) {
		t.Errorf("Suspend err = %v, must not include ignored errors", err)
	}
	if gotGrace != finalpass.Grace {
		t.Errorf("clock wait duration = %v, want %v", gotGrace, finalpass.Grace)
	}
	called := pass.getCalls()
	slices.Sort(called)
	if !slices.Equal(called, []domain.VaultID{"v1", "v2", "v3"}) {
		t.Errorf("flushed vaults = %v, want [v1 v2 v3] (excluding v-unlinked)", called)
	}

	// Second Suspend is idempotent and does not flush again.
	callsBefore := h.calls
	if err := life.Suspend(t.Context()); err != nil {
		t.Fatalf("second Suspend: %v", err)
	}
	if h.calls != callsBefore {
		t.Errorf("second Suspend called GetVaults: before=%d after=%d", callsBefore, h.calls)
	}
}

func TestLifecycle_SuspendGraceExpiryCancelsHangingPassesAndReportsError(t *testing.T) {
	t.Parallel()
	passStarted := make(chan struct{})
	passCanceled := make(chan struct{})
	releaseGrace := make(chan error, 1)

	pass := &stubPass{
		execute: func(ctx context.Context, _ domain.VaultID) error {
			close(passStarted)
			<-ctx.Done()
			close(passCanceled)
			return ctx.Err()
		},
	}
	h := &stubHost{vaults: []domain.Vault{{ID: "v1"}}}
	links := &stubLinks{links: map[domain.VaultID]vaultlink.Link{"v1": {RemoteVaultID: "01"}}}
	clock := &stubClock{
		waitFn: func(_ context.Context, d time.Duration) error {
			if d != finalpass.Grace {
				t.Errorf("grace duration = %v, want %v", d, finalpass.Grace)
			}
			return <-releaseGrace
		},
	}
	life := newUnitLifecycle(pass, map[string]Loop{"sync": &stubLoop{}}, h, links, clock, nil)

	errGrace := errors.New("grace timer fault")
	resultCh := make(chan error, 1)
	go func() { resultCh <- life.Suspend(t.Context()) }()

	<-passStarted
	releaseGrace <- errGrace
	<-passCanceled

	err := <-resultCh
	if !errors.Is(err, errGrace) {
		t.Errorf("Suspend grace error = %v, want errGrace", err)
	}
}

func TestLifecycle_SuspendPropagatesGetVaultsError(t *testing.T) {
	t.Parallel()
	errHost := errors.New("host unavailable")
	h := &stubHost{err: errHost}
	life := newUnitLifecycle(&stubPass{}, map[string]Loop{"sync": &stubLoop{}}, h, &stubLinks{}, &stubClock{}, nil)

	if err := life.Suspend(t.Context()); !errors.Is(err, errHost) {
		t.Errorf("Suspend GetVaults err = %v, want errHost", err)
	}
}
