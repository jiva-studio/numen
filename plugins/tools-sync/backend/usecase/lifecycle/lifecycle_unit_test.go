package lifecycle

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	sessiondomain "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/finalpass"
)

type stubPass struct {
	mu      sync.Mutex
	calls   []domain.VaultID
	execute func(ctx context.Context, id domain.VaultID) error
}

func (p *stubPass) Execute(ctx context.Context, id domain.VaultID) error {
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

type stubStream struct {
	mu     sync.Mutex
	starts int
	watch  func(ctx context.Context, changed func(domain.VaultID)) error
}

func (s *stubStream) Watch(ctx context.Context, changed func(domain.VaultID)) error {
	s.mu.Lock()
	s.starts++
	fn := s.watch
	s.mu.Unlock()
	if fn != nil {
		return fn(ctx, changed)
	}
	<-ctx.Done()
	return ctx.Err()
}

func (s *stubStream) countStarts() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.starts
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

func newUnitLifecycle(pass *stubPass, loop *stubLoop, stream *stubStream, h *stubHost, links *stubLinks, clock *stubClock, isUnreachable func(error) bool) *Lifecycle {
	if isUnreachable == nil {
		isUnreachable = func(error) bool { return false }
	}
	return NewLifecycle(Deps{
		Pass:          pass,
		Loop:          loop,
		Stream:        stream,
		FinalPass:     finalpass.NewFinalPass(finalpass.Deps{Pass: pass, Host: h, State: links, Clock: clock, IsUnreachable: isUnreachable}),
		IsUnreachable: isUnreachable,
	})
}

func TestLifecycle_ResumeDetachesContextIsIdempotentAndHandlesStreamHints(t *testing.T) {
	t.Parallel()
	hintDone := make(chan struct{})
	errHint := errors.New("hint pass failure")
	errCustomUnreachable := errors.New("custom unreachable")

	pass := &stubPass{
		execute: func(_ context.Context, id domain.VaultID) error {
			switch id {
			case "v1":
				return errHint
			case "v2":
				return errCustomUnreachable
			default:
				return nil
			}
		},
	}
	loopStarted := make(chan struct{})
	loopCtxErr := make(chan error, 1)
	loop := &stubLoop{
		execute: func(ctx context.Context) error {
			close(loopStarted)
			<-ctx.Done()
			loopCtxErr <- ctx.Err()
			return sessiondomain.ErrUnreachable
		},
	}
	stream := &stubStream{
		watch: func(ctx context.Context, changed func(domain.VaultID)) error {
			changed("v1")
			changed("v2")
			close(hintDone)
			<-ctx.Done()
			return ctx.Err()
		},
	}
	h := &stubHost{}
	links := &stubLinks{links: map[domain.VaultID]vaultlink.Link{}}
	clock := &stubClock{}
	life := newUnitLifecycle(pass, loop, stream, h, links, clock, func(err error) bool {
		return errors.Is(err, errCustomUnreachable)
	})

	// Cancel caller context immediately after Resume: runCtx must stay alive.
	callerCtx, cancelCaller := context.WithCancel(t.Context())
	if err := life.Resume(callerCtx); err != nil {
		t.Fatalf("Resume: %v", err)
	}
	<-loopStarted
	<-hintDone
	cancelCaller()

	// Second Resume while running is a no-op.
	if err := life.Resume(t.Context()); err != nil {
		t.Fatalf("second Resume: %v", err)
	}
	if loop.countStarts() != 1 || stream.countStarts() != 1 {
		t.Fatalf("starts = (loop=%d, stream=%d), want (1, 1)", loop.countStarts(), stream.countStarts())
	}
	select {
	case err := <-loopCtxErr:
		t.Fatalf("loop stopped when caller context was canceled: %v", err)
	default:
	}

	// Suspend collects non-ignored error (errHint), ignores ErrUnreachable and custom unreachable.
	err := life.Suspend(t.Context())
	if !errors.Is(err, errHint) {
		t.Errorf("Suspend err = %v, want errHint", err)
	}
	if errors.Is(err, errCustomUnreachable) || errors.Is(err, sessiondomain.ErrUnreachable) {
		t.Errorf("Suspend err = %v, must not include ignored unreachable errors", err)
	}
	if ctxErr := <-loopCtxErr; !errors.Is(ctxErr, context.Canceled) {
		t.Errorf("loop ctx err after Suspend = %v, want context.Canceled", ctxErr)
	}

	// Resume after Suspend starts fresh loop and stream.
	loopStarted = make(chan struct{})
	hintDone = make(chan struct{})
	if err := life.Resume(t.Context()); err != nil {
		t.Fatalf("Resume after Suspend: %v", err)
	}
	<-loopStarted
	<-hintDone
	if loop.countStarts() != 2 || stream.countStarts() != 2 {
		t.Errorf("starts after second Resume = (loop=%d, stream=%d), want (2, 2)", loop.countStarts(), stream.countStarts())
	}
	if err := life.Close(); !errors.Is(err, errHint) {
		t.Errorf("Close err = %v, want errHint", err)
	}
}

func TestLifecycle_CloseStopsWithoutFlushAndBlocksFutureCalls(t *testing.T) {
	t.Parallel()
	errLoop := errors.New("loop failure")
	errStream := errors.New("stream failure")

	pass := &stubPass{}
	loop := &stubLoop{
		execute: func(ctx context.Context) error {
			<-ctx.Done()
			return errLoop
		},
	}
	stream := &stubStream{
		watch: func(ctx context.Context, _ func(domain.VaultID)) error {
			<-ctx.Done()
			return errStream
		},
	}
	h := &stubHost{vaults: []domain.Vault{{ID: "v1"}}}
	links := &stubLinks{links: map[domain.VaultID]vaultlink.Link{"v1": {RemoteVaultID: "0102"}}}
	life := newUnitLifecycle(pass, loop, stream, h, links, &stubClock{}, nil)

	// Close before Resume returns nil and marks closed + flushed.
	idleLife := newUnitLifecycle(&stubPass{}, &stubLoop{}, &stubStream{}, h, links, &stubClock{}, nil)
	if err := idleLife.Close(); err != nil {
		t.Fatalf("Close when idle: %v", err)
	}
	if err := idleLife.Suspend(t.Context()); err != nil {
		t.Fatalf("Suspend after Close: %v", err)
	}
	if h.calls != 0 {
		t.Errorf("GetVaults calls after Close+Suspend = %d, want 0", h.calls)
	}

	// Close while running returns joined loop + stream errors and performs no flush.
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

	// Resume and Suspend after Close are no-ops.
	if err := life.Resume(t.Context()); err != nil {
		t.Fatalf("Resume after Close: %v", err)
	}
	if loop.countStarts() != 1 || stream.countStarts() != 1 {
		t.Errorf("Resume after Close started loop/stream: (%d, %d)", loop.countStarts(), stream.countStarts())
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
	life := newUnitLifecycle(pass, &stubLoop{}, &stubStream{}, h, links, clock, func(err error) bool {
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
	life := newUnitLifecycle(pass, &stubLoop{}, &stubStream{}, h, links, clock, nil)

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
	life := newUnitLifecycle(&stubPass{}, &stubLoop{}, &stubStream{}, h, &stubLinks{}, &stubClock{}, nil)

	if err := life.Suspend(t.Context()); !errors.Is(err, errHost) {
		t.Errorf("Suspend GetVaults err = %v, want errHost", err)
	}
}
