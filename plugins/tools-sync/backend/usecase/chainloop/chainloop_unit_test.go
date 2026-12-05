package chainloop

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
)

var (
	errFakePublish  = errors.New("fake publish failure")
	errFakeAdopt    = errors.New("fake adopt failure")
	errFakeHealth   = errors.New("fake health failure")
	errFakeWaitStop = errors.New("fake wait stop")
)

type fakeCourier struct {
	calls  int
	failOn func(call int) error
}

func (f *fakeCourier) Execute(context.Context) (bool, error) {
	f.calls++
	if f.failOn != nil {
		return false, f.failOn(f.calls)
	}
	return false, nil
}

type fakeHealth struct {
	reportErr error
	clearErr  error
	reported  []health.Item
	cleared   []string
}

func (f *fakeHealth) Report(_ context.Context, item health.Item) error {
	f.reported = append(f.reported, item)
	return f.reportErr
}

func (f *fakeHealth) Clear(_ context.Context, key string) error {
	f.cleared = append(f.cleared, key)
	return f.clearErr
}

type fakeClock struct {
	waits  []time.Duration
	onWait func(call int) error
}

func (f *fakeClock) Now() time.Time { return time.Date(2026, time.November, 24, 12, 0, 0, 0, time.UTC) }

func (f *fakeClock) Wait(_ context.Context, d time.Duration) error {
	f.waits = append(f.waits, d)
	return f.onWait(len(f.waits))
}

func stopAfter(rounds int) func(call int) error {
	return func(call int) error {
		if call >= rounds {
			return errFakeWaitStop
		}
		return nil
	}
}

func TestLoop_RunsAdoptEveryThirtyRounds(t *testing.T) {
	t.Parallel()
	publish, adopt := &fakeCourier{}, &fakeCourier{}
	clock := &fakeClock{onWait: stopAfter(31)}

	err := NewLoop(Deps{Publish: publish, Adopt: adopt, Clock: clock, Health: &fakeHealth{}}).Execute(t.Context())

	if !errors.Is(err, errFakeWaitStop) {
		t.Fatalf("err = %v, want %v", err, errFakeWaitStop)
	}
	if publish.calls != 31 {
		t.Fatalf("publish ran %d times, want 31", publish.calls)
	}
	// Adopt ran on round 0 and round 30 only.
	if adopt.calls != 2 {
		t.Fatalf("adopt ran %d times, want 2 (round 0 and round 30)", adopt.calls)
	}
	for i, w := range clock.waits {
		if w != publishInterval {
			t.Fatalf("wait[%d] = %v, want %v", i, w, publishInterval)
		}
	}
}

func TestLoop_BackoffDoublesCapsAtOneMinuteAndResetsOnSuccess(t *testing.T) {
	t.Parallel()
	// Rounds 0..7 fail, round 8 publishes.
	publish := &fakeCourier{failOn: func(call int) error {
		if call <= 8 {
			return errFakePublish
		}
		return nil
	}}
	clock := &fakeClock{onWait: stopAfter(9)}

	err := NewLoop(Deps{Publish: publish, Adopt: &fakeCourier{}, Clock: clock, Health: &fakeHealth{}}).Execute(t.Context())

	if !errors.Is(err, errFakeWaitStop) {
		t.Fatalf("err = %v, want %v", err, errFakeWaitStop)
	}
	want := []time.Duration{
		time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second, 32 * time.Second,
		time.Minute, time.Minute, time.Second,
	}
	if len(clock.waits) != len(want) {
		t.Fatalf("waits = %v, want %v", clock.waits, want)
	}
	for i := range want {
		if clock.waits[i] != want[i] {
			t.Fatalf("wait[%d] = %v, want %v", i, clock.waits[i], want[i])
		}
	}
}

func TestLoop_JoinsWaitPublishAndAdoptErrors(t *testing.T) {
	t.Parallel()
	publish := &fakeCourier{failOn: func(int) error { return errFakePublish }}
	adopt := &fakeCourier{failOn: func(int) error { return errFakeAdopt }}
	clock := &fakeClock{onWait: stopAfter(1)}

	err := NewLoop(Deps{Publish: publish, Adopt: adopt, Clock: clock, Health: &fakeHealth{}}).Execute(t.Context())

	if !errors.Is(err, errFakeWaitStop) || !errors.Is(err, errFakePublish) || !errors.Is(err, errFakeAdopt) {
		t.Fatalf("err = %v, want joined wait, publish and adopt errors", err)
	}
}

func TestLoop_BacksOffOnAdoptFailureAlone(t *testing.T) {
	t.Parallel()
	publish := &fakeCourier{failOn: func(call int) error {
		if call == 1 {
			return nil
		}
		return errFakePublish
	}}
	adopt := &fakeCourier{failOn: func(int) error { return errFakeAdopt }}
	clock := &fakeClock{onWait: stopAfter(2)}

	err := NewLoop(Deps{Publish: publish, Adopt: adopt, Clock: clock, Health: &fakeHealth{}}).Execute(t.Context())

	if !errors.Is(err, errFakeWaitStop) {
		t.Fatalf("err = %v, want %v", err, errFakeWaitStop)
	}
	// Round 0 adopt failed -> wait doubles to 2s; round 1 publish failed -> wait stays 2s.
	if len(clock.waits) != 2 || clock.waits[0] != time.Second || clock.waits[1] != 2*time.Second {
		t.Fatalf("waits = %v, want [1s 2s]", clock.waits)
	}
}

func TestLoop_ReportPublishHealthStateMachineAndTruncation(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	h := &fakeHealth{clearErr: errFakeHealth}
	loop := NewLoop(Deps{Publish: &fakeCourier{}, Adopt: &fakeCourier{}, Clock: &fakeClock{onWait: stopAfter(1)}, Health: h})

	// First good round tries to clear; Clear fails so isClean stays false.
	loop.reportPublish(ctx, nil)
	if len(h.cleared) != 1 || h.cleared[0] != publishFailedKey {
		t.Fatalf("cleared = %v, want [%s]", h.cleared, publishFailedKey)
	}

	// Second good round retries Clear and succeeds -> isClean becomes true.
	h.clearErr = nil
	loop.reportPublish(ctx, nil)
	if len(h.cleared) != 2 {
		t.Fatalf("cleared = %d, want 2", len(h.cleared))
	}

	// Third good round skips Clear.
	loop.reportPublish(ctx, nil)
	if len(h.cleared) != 2 {
		t.Fatalf("cleared = %d, want 2 when already clean", len(h.cleared))
	}

	// Publish failure with long message truncates detail to maxDetail runes; Report fails so isFailed stays false.
	h.reportErr = errFakeHealth
	loop.reportPublish(ctx, errors.New(strings.Repeat("é", maxDetail+20)))
	if len(h.reported) != 1 {
		t.Fatalf("reported = %d, want 1", len(h.reported))
	}
	got := h.reported[0]
	if got.Key != publishFailedKey || got.Severity != health.Warning || got.Text != publishFailedText {
		t.Fatalf("reported item = %+v", got)
	}
	if utf8.RuneCountInString(got.Detail) != maxDetail {
		t.Fatalf("detail rune count = %d, want %d", utf8.RuneCountInString(got.Detail), maxDetail)
	}

	// Because Report failed, a subsequent good round does not call Clear while isClean is true.
	loop.reportPublish(ctx, nil)
	if len(h.cleared) != 2 {
		t.Fatalf("cleared = %d, want 2 when Report had failed", len(h.cleared))
	}

	// Now Report succeeds -> isFailed becomes true, so next good round calls Clear.
	h.reportErr = nil
	loop.reportPublish(ctx, errFakePublish)
	loop.reportPublish(ctx, nil)
	if len(h.cleared) != 3 {
		t.Fatalf("cleared = %d, want 3 after reported failure cleared", len(h.cleared))
	}
}

func TestTruncate_HandlesExactLimitAndOverLimit(t *testing.T) {
	t.Parallel()
	exact := strings.Repeat("a", maxDetail)
	if got := truncate(exact, maxDetail); got != exact {
		t.Fatalf("exact length string changed: len=%d", len(got))
	}
	if got := truncate("short", maxDetail); got != "short" {
		t.Fatalf("short string = %q, want %q", got, "short")
	}
	got := truncate(strings.Repeat("日", maxDetail+5), maxDetail)
	if utf8.RuneCountInString(got) != maxDetail || !utf8.ValidString(got) {
		t.Fatalf("truncated rune count = %d, valid = %v", utf8.RuneCountInString(got), utf8.ValidString(got))
	}
}
