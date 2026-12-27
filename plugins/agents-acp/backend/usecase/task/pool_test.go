package task

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	contract "github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/acp"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
)

type fakeClock struct {
	mu  sync.Mutex
	now time.Time
}

func newFakeClock() *fakeClock {
	return &fakeClock{now: time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)}
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

type fakeServedTools struct {
	url        string
	token      string
	closeErr   error
	closeCalls int
	mu         sync.Mutex
}

func (s *fakeServedTools) GetURL() string   { return s.url }
func (s *fakeServedTools) GetToken() string { return s.token }
func (s *fakeServedTools) Close(context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closeCalls++
	return s.closeErr
}

func (s *fakeServedTools) closedCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closeCalls
}

func TestConversationToolsPromptAndNotes(t *testing.T) {
	conv := newConversation()

	conv.setTools([]*tools.ToolInfo{
		{Name: "b_tool", Instructions: []string{"First rule.", "Shared rule."}},
		{Name: "a_tool", Instructions: []string{"Shared rule.", "Second rule."}},
	})
	if got := conv.listNames(); !slices.Equal(got, []string{"a_tool", "b_tool"}) {
		t.Fatalf("listNames = %v, want [a_tool b_tool]", got)
	}

	req := &contract.TaskRequest{
		Prompt: "do the work",
		ContextNotes: []*contract.ContextNote{
			{Path: "notes/a.md", Title: "Alpha", Text: "body a"},
			{Path: "notes/b.md", Text: "body b"},
		},
	}

	first := conv.writePrompt(req)
	wantFirst := []string{
		"First rule. Shared rule. Second rule.",
		"The note notes/a.md (Alpha):\n\nbody a",
		"The note notes/b.md:\n\nbody b",
		"do the work",
	}
	if !slices.Equal(first, wantFirst) {
		t.Fatalf("first writePrompt = %#v, want %#v", first, wantFirst)
	}

	conv.isPrompted = true
	second := conv.writePrompt(&contract.TaskRequest{Prompt: "follow up"})
	if !slices.Equal(second, []string{"follow up"}) {
		t.Fatalf("second writePrompt = %#v, want [follow up]", second)
	}
}

func TestConversationSetSessionWhenClosedAndIdempotentClose(t *testing.T) {
	conv := newConversation()

	// Close when session is nil is a no-op, and second close is idempotent.
	if err := conv.close(t.Context(), false); err != nil {
		t.Fatalf("first close = %v, want nil", err)
	}
	if err := conv.close(t.Context(), true); err != nil {
		t.Fatalf("second close = %v, want nil", err)
	}

	// Setting session after close closes the session and served tools and returns errClosed.
	errServed := errors.New("served close failed")
	served := &fakeServedTools{closeErr: errServed}
	sess := openStubSession(t, nil)
	err := conv.setSession(t.Context(), sess, served)
	if !errors.Is(err, errClosed) || !errors.Is(err, errServed) {
		t.Fatalf("setSession on closed conv = %v, want joined errClosed and errServed", err)
	}
	if served.closedCount() != 1 {
		t.Fatalf("served.closedCount() = %d, want 1", served.closedCount())
	}
}

func TestPoolEmptyKeyAcquireAndRelease(t *testing.T) {
	clk := newFakeClock()
	p := newPool[*conversation](clk)

	convLease, err := p.acquire(t.Context(), "", newConversation)
	conv, isNew, isKept := convLease.entry, convLease.isNew, convLease.isKept
	if err != nil || !isNew || isKept {
		t.Fatalf("acquire('') = (%v, %v, %v, %v), want (conv, true, false, nil)", conv, isNew, isKept, err)
	}
	errServed := errors.New("ephemeral close error")
	served := &fakeServedTools{closeErr: errServed}
	if err := conv.value.setSession(t.Context(), openStubSession(t, nil), served); err != nil {
		t.Fatal(err)
	}
	p.release(t.Context(), conv, isKept, false)
	if served.closedCount() != 1 {
		t.Fatalf("ephemeral served closedCount = %d, want 1", served.closedCount())
	}
	if got := p.closeIdleConversations(t.Context()); !errors.Is(got, errServed) {
		t.Fatalf("closeIdleConversations = %v, want %v", got, errServed)
	}
	// Errors were drained by takeErrors.
	if got := p.closeIdleConversations(t.Context()); got != nil {
		t.Fatalf("second closeIdleConversations = %v, want nil", got)
	}
}

func TestPoolAcquireWaitCanceledAndBrokenReacquire(t *testing.T) {
	clk := newFakeClock()
	p := newPool[*conversation](clk)

	firstLease, err := p.acquire(t.Context(), "conv-1", newConversation)
	first, isNew, isKept := firstLease.entry, firstLease.isNew, firstLease.isKept
	if err != nil || !isNew || !isKept {
		t.Fatalf("first acquire = (%v, %v, %v, %v)", first, isNew, isKept, err)
	}

	// While first holds the turn token, a second acquire with canceled context fails with ctx.Err().
	canceledCtx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := p.acquire(canceledCtx, "conv-1", newConversation); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled acquire = %v, want context.Canceled", err)
	}

	// A third acquire waits for first; when first releases as broken (isGone=true), third creates a new conv.
	done := make(chan struct{})
	var second *entry[*conversation]
	var secondNew, secondKept bool
	var secondErr error
	var secondLease lease[*conversation]
	go func() {
		defer close(done)
		secondLease, secondErr = p.acquire(t.Context(), "conv-1", newConversation)
		second, secondNew, secondKept = secondLease.entry, secondLease.isNew, secondLease.isKept
	}()

	// Release first as broken (forced stop).
	if err := first.value.setSession(t.Context(), openStubSession(t, nil), nil); err != nil {
		t.Fatal(err)
	}
	p.release(t.Context(), first, isKept, true)

	<-done
	if secondErr != nil || !secondNew || !secondKept || second == first {
		t.Fatalf("second acquire after broken = (%v, %v, %v, %v), want fresh kept conv", second, secondNew, secondKept, secondErr)
	}
	p.release(t.Context(), second, secondKept, false)
	if err := p.close(t.Context()); err != nil {
		t.Fatalf("pool close = %v", err)
	}
}

func TestPoolEvictionAndFullActivePool(t *testing.T) {
	clk := newFakeClock()
	p := newPool[*conversation](clk)

	// Fill pool with maxSessions (8) active conversations.
	active := make([]*entry[*conversation], 0, maxSessions)
	for i := range maxSessions {
		clk.advance(time.Second)
		convLease, err := p.acquire(t.Context(), fmt.Sprintf("k-%d", i), newConversation)
		conv, isNew, isKept := convLease.entry, convLease.isNew, convLease.isKept
		if err != nil || !isNew || !isKept {
			t.Fatalf("acquire k-%d = (%v, %v, %v)", i, isNew, isKept, err)
		}
		active = append(active, conv)
	}

	// When all 8 are active, 9th acquire has no room -> isKept=false.
	overflowLease, err := p.acquire(t.Context(), "k-overflow", newConversation)
	overflow, isNew, isKept := overflowLease.entry, overflowLease.isNew, overflowLease.isKept
	if err != nil || !isNew || isKept {
		t.Fatalf("overflow acquire = (%v, %v, %v), want (true, false, nil)", isNew, isKept, err)
	}
	p.release(t.Context(), overflow, isKept, false)

	// Release k-0 (oldest) and k-1 so k-0 is the least recently used idle conversation.
	clk.advance(time.Second)
	p.release(t.Context(), active[0], true, false)
	clk.advance(time.Second)
	p.release(t.Context(), active[1], true, false)

	// Acquiring k-new evicts active[0].
	newestLease, err := p.acquire(t.Context(), "k-new", newConversation)
	newest, isNew, isKept := newestLease.entry, newestLease.isNew, newestLease.isKept
	if err != nil || !isNew || !isKept || newest == nil {
		t.Fatalf("k-new acquire = (%v, %v, %v, %v), want (conv, true, true, nil)", newest, isNew, isKept, err)
	}
	if !active[0].isGone {
		t.Fatal("expected oldest idle conversation active[0] to be evicted")
	}

	// Pool close force-stops running conversations (active[2..7], newest) and closes idle (active[1]).
	if err := p.close(t.Context()); err != nil {
		t.Fatalf("pool close = %v", err)
	}

	// Acquire on closed pool returns errClosed.
	if _, err := p.acquire(t.Context(), "after-close", newConversation); !errors.Is(err, errClosed) {
		t.Fatalf("acquire after close = %v, want errClosed", err)
	}
}

func TestANinthConversationClosesTheOneUnusedForTheLongestTime(t *testing.T) {
	const limit = 8
	clock := newFakeClock()
	subject := newPool[*conversation](clock)
	acquire := func(key string) *entry[*conversation] {
		lease, err := subject.acquire(t.Context(), key, newConversation)
		if err != nil || !lease.isNew || !lease.isKept {
			t.Fatalf("acquire(%s) = %+v, %v, want a new conversation that is kept", key, lease, err)
		}
		return lease.entry
	}
	served := make([]*fakeServedTools, limit)
	first := make([]*entry[*conversation], limit)
	for i := range limit {
		served[i], first[i] = new(fakeServedTools), acquire(fmt.Sprintf("first-%d", i))
		if err := first[i].value.setSession(t.Context(), openStubSession(t, nil), served[i]); err != nil {
			t.Fatal(err)
		}
	}
	order := []int{3, 0, 7, 1, 6, 2, 5, 4}
	for _, i := range order {
		clock.advance(time.Second)
		subject.release(t.Context(), first[i], true, false)
	}

	for count, i := range order {
		acquire(fmt.Sprintf("next-%d", i))
		for later, other := range order {
			if want := later <= count; (served[other].closedCount() == 1) != want {
				t.Errorf("after %d more conversations, conversation %d is closed: %v, want %v", count+1, other, !want, want)
			}
		}
		if len(subject.kept) != limit {
			t.Errorf("%d conversations are kept, want %d", len(subject.kept), limit)
		}
	}
	if err := subject.close(t.Context()); err != nil {
		t.Errorf("close = %v", err)
	}
}

func TestPoolCloseIdleConversations(t *testing.T) {
	clk := newFakeClock()
	p := newPool[*conversation](clk)

	oldConvLease, err := p.acquire(t.Context(), "old", newConversation)
	oldConv := oldConvLease.entry
	if err != nil {
		t.Fatal(err)
	}
	oldServed := &fakeServedTools{}
	if err := oldConv.value.setSession(t.Context(), openStubSession(t, nil), oldServed); err != nil {
		t.Fatal(err)
	}
	p.release(t.Context(), oldConv, true, false)

	clk.advance(time.Minute)
	freshConvLease, err := p.acquire(t.Context(), "fresh", newConversation)
	freshConv := freshConvLease.entry
	if err != nil {
		t.Fatal(err)
	}
	freshServed := &fakeServedTools{}
	if err := freshConv.value.setSession(t.Context(), openStubSession(t, nil), freshServed); err != nil {
		t.Fatal(err)
	}
	p.release(t.Context(), freshConv, true, false)

	// oldConv is idle for 30 minutes, freshConv for 29.
	clk.advance(29 * time.Minute)
	if err := p.closeIdleConversations(t.Context()); err != nil {
		t.Fatalf("closeIdleConversations = %v", err)
	}
	if oldServed.closedCount() != 1 {
		t.Fatalf("oldServed closedCount = %d, want 1", oldServed.closedCount())
	}
	if freshServed.closedCount() != 0 {
		t.Fatalf("freshServed closedCount = %d, want 0", freshServed.closedCount())
	}
	if err := p.close(t.Context()); err != nil {
		t.Fatalf("pool close = %v", err)
	}
	if freshServed.closedCount() != 1 {
		t.Fatalf("freshServed closedCount after pool close = %d, want 1", freshServed.closedCount())
	}
}
