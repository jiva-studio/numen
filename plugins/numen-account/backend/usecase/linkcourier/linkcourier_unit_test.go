package linkcourier

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/domain/relay"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/ports"
)

func getFixedTime() time.Time {
	return time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
}

type workCall struct {
	since uint64
	wait  time.Duration
}

type fakeLinkCore struct {
	mu           sync.Mutex
	workCalls    []workCall
	getWorkFn    func(ctx context.Context, since uint64, wait time.Duration) (ports.LinkWork, error)
	setChannels  [][]byte
	setChannelFn func(ctx context.Context, id []byte) error
	inbounds     [][]byte
	putInboundFn func(ctx context.Context, blob []byte) error
}

func (f *fakeLinkCore) GetLinkWork(ctx context.Context, sinceVersion uint64, wait time.Duration) (ports.LinkWork, error) {
	f.mu.Lock()
	f.workCalls = append(f.workCalls, workCall{since: sinceVersion, wait: wait})
	fn := f.getWorkFn
	f.mu.Unlock()
	if fn != nil {
		return fn(ctx, sinceVersion, wait)
	}
	return ports.LinkWork{}, context.Canceled
}

func (f *fakeLinkCore) SetLinkChannel(ctx context.Context, id []byte) error {
	f.mu.Lock()
	f.setChannels = append(f.setChannels, bytes.Clone(id))
	fn := f.setChannelFn
	f.mu.Unlock()
	if fn != nil {
		return fn(ctx, id)
	}
	return nil
}

func (f *fakeLinkCore) PutLinkInbound(ctx context.Context, blob []byte) error {
	f.mu.Lock()
	f.inbounds = append(f.inbounds, bytes.Clone(blob))
	fn := f.putInboundFn
	f.mu.Unlock()
	if fn != nil {
		return fn(ctx, blob)
	}
	return nil
}

type sendCall struct {
	channelID []byte
	to        relay.Side
	body      []byte
}

type waitMsgCall struct {
	channelID []byte
	reader    relay.Side
	afterSeq  uint32
	wait      time.Duration
}

type fakeRelay struct {
	mu          sync.Mutex
	createCalls int
	createFn    func(ctx context.Context) (relay.Channel, error)
	sends       []sendCall
	sendFn      func(ctx context.Context, channelID []byte, to relay.Side, body []byte) (uint32, error)
	waitCalls   []waitMsgCall
	waitFn      func(ctx context.Context, channelID []byte, reader relay.Side, afterSeq uint32, wait time.Duration) (relay.Messages, error)
	closedIDs   [][]byte
	closeFn     func(ctx context.Context, channelID []byte) error
}

func (f *fakeRelay) CreateChannel(ctx context.Context) (relay.Channel, error) {
	f.mu.Lock()
	f.createCalls++
	fn := f.createFn
	f.mu.Unlock()
	if fn != nil {
		return fn(ctx)
	}
	return relay.Channel{ID: []byte("chan-created-16b"), ExpiresAt: getFixedTime().Add(5 * time.Minute)}, nil
}

func (f *fakeRelay) SendMessage(ctx context.Context, channelID []byte, to relay.Side, body []byte) (uint32, error) {
	f.mu.Lock()
	f.sends = append(f.sends, sendCall{channelID: bytes.Clone(channelID), to: to, body: bytes.Clone(body)})
	seq := checkedint.ClampUint32(len(f.sends))
	fn := f.sendFn
	f.mu.Unlock()
	if fn != nil {
		return fn(ctx, channelID, to, body)
	}
	return seq, nil
}

func (f *fakeRelay) WaitMessages(ctx context.Context, channelID []byte, reader relay.Side, afterSeq uint32, wait time.Duration) (relay.Messages, error) {
	f.mu.Lock()
	f.waitCalls = append(f.waitCalls, waitMsgCall{channelID: bytes.Clone(channelID), reader: reader, afterSeq: afterSeq, wait: wait})
	fn := f.waitFn
	f.mu.Unlock()
	if fn != nil {
		return fn(ctx, channelID, reader, afterSeq, wait)
	}
	<-ctx.Done()
	return relay.Messages{}, ctx.Err()
}

func (f *fakeRelay) CloseChannel(ctx context.Context, channelID []byte) error {
	f.mu.Lock()
	f.closedIDs = append(f.closedIDs, bytes.Clone(channelID))
	fn := f.closeFn
	f.mu.Unlock()
	if fn != nil {
		return fn(ctx, channelID)
	}
	return nil
}

type fakeHealth struct {
	mu       sync.Mutex
	reported []health.Item
	reportFn func(ctx context.Context, item health.Item) error
	cleared  []string
	clearFn  func(ctx context.Context, key string) error
}

func (f *fakeHealth) Report(ctx context.Context, item health.Item) error {
	f.mu.Lock()
	f.reported = append(f.reported, item)
	fn := f.reportFn
	f.mu.Unlock()
	if fn != nil {
		return fn(ctx, item)
	}
	return nil
}

func (f *fakeHealth) Clear(ctx context.Context, key string) error {
	f.mu.Lock()
	f.cleared = append(f.cleared, key)
	fn := f.clearFn
	f.mu.Unlock()
	if fn != nil {
		return fn(ctx, key)
	}
	return nil
}

type fakeJitter struct{}

func (fakeJitter) Pick(limit time.Duration) time.Duration { return limit }

type fakeClock struct {
	mu     sync.Mutex
	waits  []time.Duration
	waitFn func(ctx context.Context, d time.Duration) error
}

func (f *fakeClock) Now() time.Time { return getFixedTime() }

func (f *fakeClock) Wait(ctx context.Context, d time.Duration) error {
	f.mu.Lock()
	f.waits = append(f.waits, d)
	fn := f.waitFn
	f.mu.Unlock()
	if fn != nil {
		return fn(ctx, d)
	}
	return ctx.Err()
}

type courierHarness struct {
	core    *fakeLinkCore
	relay   *fakeRelay
	health  *fakeHealth
	clock   *fakeClock
	courier *Courier
}

func newCourierHarness() *courierHarness {
	core := &fakeLinkCore{}
	rel := &fakeRelay{}
	hlth := &fakeHealth{}
	clk := &fakeClock{}
	c := NewCourier(Deps{
		Core:          core,
		Relay:         rel,
		Health:        hlth,
		Clock:         clk,
		Jitter:        fakeJitter{},
		Server:        "https://sync.example",
		IsSameAddress: func(a, b string) bool { return a == b },
	})
	return &courierHarness{
		core:    core,
		relay:   rel,
		health:  hlth,
		clock:   clk,
		courier: c,
	}
}

func TestGetSideAndGetOtherSide(t *testing.T) {
	ch := []byte("chan-1")
	if got := getSide(ch, ch); got != relay.Displayer {
		t.Errorf("getSide(same) = %v, want Displayer", got)
	}
	if got := getSide(ch, []byte("other")); got != relay.Scanner {
		t.Errorf("getSide(different) = %v, want Scanner", got)
	}
	if got := getOtherSide(relay.Displayer); got != relay.Scanner {
		t.Errorf("getOtherSide(Displayer) = %v, want Scanner", got)
	}
	if got := getOtherSide(relay.Scanner); got != relay.Displayer {
		t.Errorf("getOtherSide(Scanner) = %v, want Displayer", got)
	}
}

func TestCourierCarryOtherServer(t *testing.T) {
	t.Run("reports link-other-server once and returns true", func(t *testing.T) {
		h := newCourierHarness()
		var created []byte
		var current channelState
		work := ports.LinkWork{Version: 1, IsActive: true, Server: "https://other.example", WantsChannel: true}

		if err := h.courier.carry(t.Context(), work, &created, &current); err != nil {
			t.Fatalf("carry = false, want true")
		}
		if err := h.courier.carry(t.Context(), work, &created, &current); err != nil {
			t.Fatalf("second carry = false, want true")
		}
		if len(h.health.reported) != 1 {
			t.Fatalf("reported len = %d, want 1", len(h.health.reported))
		}
		item := h.health.reported[0]
		if item.Key != healthOtherKey || item.Severity != health.Warning || item.Text != healthOtherText || item.Detail == "" {
			t.Errorf("unexpected health item: %+v", item)
		}
		if h.relay.createCalls != 0 {
			t.Errorf("expected no CreateChannel calls for other server")
		}
	})

	t.Run("retries reporting when Health.Report fails", func(t *testing.T) {
		h := newCourierHarness()
		fail := true
		h.health.reportFn = func(context.Context, health.Item) error {
			if fail {
				return errors.New("report err")
			}
			return nil
		}
		var created []byte
		var current channelState
		work := ports.LinkWork{Version: 1, IsActive: true, Server: "https://other.example"}

		if err := h.courier.carry(t.Context(), work, &created, &current); err != nil {
			t.Fatal(err)
		}
		fail = false
		if err := h.courier.carry(t.Context(), work, &created, &current); err != nil {
			t.Fatal(err)
		}
		if len(h.health.reported) != 2 {
			t.Errorf("reported len = %d, want 2", len(h.health.reported))
		}
	})

	t.Run("matching server proceeds normally", func(t *testing.T) {
		h := newCourierHarness()
		var created []byte
		var current channelState
		work := ports.LinkWork{Version: 1, IsActive: true, Server: "https://sync.example", WantsChannel: true}

		if err := h.courier.carry(t.Context(), work, &created, &current); err != nil {
			t.Fatalf("carry = false, want true")
		}
		if h.relay.createCalls != 1 || len(h.health.reported) != 0 {
			t.Errorf("createCalls = %d, reported = %d, want 1 and 0", h.relay.createCalls, len(h.health.reported))
		}
	})
}

func TestCourierMakeChannelAndHealthClear(t *testing.T) {
	t.Run("CreateChannel error reports health and returns false; subsequent success clears health", func(t *testing.T) {
		h := newCourierHarness()
		failCreate := true
		h.relay.createFn = func(context.Context) (relay.Channel, error) {
			if failCreate {
				return relay.Channel{}, errors.New("server down")
			}
			return relay.Channel{ID: []byte("chan-abc")}, nil
		}
		var created []byte
		var current channelState
		work := ports.LinkWork{Version: 1, IsActive: true, WantsChannel: true}

		if err := h.courier.carry(t.Context(), work, &created, &current); err == nil {
			t.Fatalf("carry = true on CreateChannel error, want false")
		}
		if len(h.health.reported) != 1 || h.health.reported[0].Key != healthKey || h.health.reported[0].Text != healthText {
			t.Fatalf("reported = %+v, want %q", h.health.reported, healthKey)
		}

		failCreate = false
		if err := h.courier.carry(t.Context(), work, &created, &current); err != nil {
			t.Fatalf("carry = false on retry, want true")
		}
		if !bytes.Equal(created, []byte("chan-abc")) {
			t.Errorf("created = %q, want chan-abc", created)
		}
		if len(h.core.setChannels) != 1 || !bytes.Equal(h.core.setChannels[0], []byte("chan-abc")) {
			t.Errorf("setChannels = %v, want [chan-abc]", h.core.setChannels)
		}
		if !slices.Equal(h.health.cleared, []string{healthKey}) {
			t.Errorf("cleared = %v, want [%s]", h.health.cleared, healthKey)
		}
	})

	t.Run("SetLinkChannel error returns false without setting created", func(t *testing.T) {
		h := newCourierHarness()
		h.core.setChannelFn = func(context.Context, []byte) error { return errors.New("core busy") }
		var created []byte
		var current channelState
		work := ports.LinkWork{Version: 1, IsActive: true, WantsChannel: true}

		if err := h.courier.carry(t.Context(), work, &created, &current); err == nil {
			t.Fatalf("carry = true on SetLinkChannel error, want false")
		}
		if len(created) != 0 {
			t.Errorf("created = %q, want empty", created)
		}
		if len(h.health.reported) != 0 {
			t.Errorf("expected no health report on SetLinkChannel error")
		}
	})

	t.Run("clear retries when Health.Clear fails", func(t *testing.T) {
		h := newCourierHarness()
		h.courier.report(t.Context())
		failClear := true
		h.health.clearFn = func(context.Context, string) error {
			if failClear {
				return errors.New("clear failed")
			}
			return nil
		}
		h.courier.clear(t.Context())
		if !h.courier.isRaised {
			t.Fatalf("isRaised = false after failed Clear")
		}
		failClear = false
		h.courier.clear(t.Context())
		if h.courier.isRaised {
			t.Fatalf("isRaised = true after successful Clear")
		}
	})
}

func TestCourierSendBlobsAndCloseChannel(t *testing.T) {
	t.Run("empty ChannelID with WantsChannel false returns true", func(t *testing.T) {
		h := newCourierHarness()
		var created []byte
		var current channelState
		if err := h.courier.carry(t.Context(), ports.LinkWork{Version: 1, IsActive: true}, &created, &current); err != nil {
			t.Fatalf("carry = false, want true")
		}
	})

	t.Run("sends blobs to other side and stops on ErrChannelGone as success", func(t *testing.T) {
		h := newCourierHarness()
		h.relay.sendFn = func(_ context.Context, _ []byte, _ relay.Side, body []byte) (uint32, error) {
			if bytes.Equal(body, []byte("b1")) {
				return 0, relay.ErrChannelGone
			}
			return 1, nil
		}
		cur := &channelState{id: []byte("ch1"), side: relay.Displayer}
		if err := h.courier.sendBlobs(t.Context(), cur, [][]byte{[]byte("b1"), []byte("b2")}); err != nil {
			t.Fatalf("sendBlobs = false on ErrChannelGone, want true")
		}
		if len(h.relay.sends) != 1 || h.relay.sends[0].to != relay.Scanner {
			t.Errorf("sends = %+v, want 1 send to Scanner", h.relay.sends)
		}
		if len(h.health.reported) != 0 {
			t.Errorf("expected no health report on ErrChannelGone")
		}
	})

	t.Run("SendMessage error reports health and returns false", func(t *testing.T) {
		h := newCourierHarness()
		h.relay.sendFn = func(context.Context, []byte, relay.Side, []byte) (uint32, error) {
			return 0, errors.New("network")
		}
		cur := &channelState{id: []byte("ch1"), side: relay.Scanner}
		if err := h.courier.sendBlobs(t.Context(), cur, [][]byte{[]byte("b1")}); err == nil {
			t.Fatalf("sendBlobs = true on error, want false")
		}
		if len(h.relay.sends) != 1 || h.relay.sends[0].to != relay.Displayer {
			t.Errorf("sends = %+v, want 1 send to Displayer", h.relay.sends)
		}
		if len(h.health.reported) != 1 || h.health.reported[0].Key != healthKey {
			t.Errorf("reported = %+v, want %q", h.health.reported, healthKey)
		}
	})

	t.Run("close handles success, idempotency, ErrChannelGone, and failure", func(t *testing.T) {
		h := newCourierHarness()
		cur := &channelState{id: []byte("ch1"), side: relay.Displayer}
		if err := h.courier.close(t.Context(), cur); err != nil {
			t.Fatalf("close = false, want true")
		}
		if !cur.isClosed || len(h.relay.closedIDs) != 1 {
			t.Fatalf("isClosed = %v, closedIDs = %d", cur.isClosed, len(h.relay.closedIDs))
		}
		if err := h.courier.close(t.Context(), cur); err != nil {
			t.Fatalf("second close = false, want true")
		}
		if len(h.relay.closedIDs) != 1 {
			t.Errorf("second close called CloseChannel again")
		}

		h2 := newCourierHarness()
		h2.relay.closeFn = func(context.Context, []byte) error { return relay.ErrChannelGone }
		cur2 := &channelState{id: []byte("ch2"), side: relay.Scanner}
		if err := h2.courier.close(t.Context(), cur2); err != nil || !cur2.isClosed {
			t.Fatalf("close on ErrChannelGone: err=%v isClosed=%v", err, cur2.isClosed)
		}
		if len(h2.health.reported) != 0 {
			t.Errorf("expected no health report on ErrChannelGone")
		}

		h3 := newCourierHarness()
		h3.relay.closeFn = func(context.Context, []byte) error { return errors.New("close failed") }
		cur3 := &channelState{id: []byte("ch3"), side: relay.Scanner}
		if err := h3.courier.close(t.Context(), cur3); err == nil || cur3.isClosed {
			t.Fatalf("close on error: err=%v isClosed=%v", err, cur3.isClosed)
		}
		if len(h3.health.reported) != 1 || h3.health.reported[0].Key != healthKey {
			t.Errorf("expected health report on close error")
		}
	})
}

func TestCourierReadInboundPaths(t *testing.T) {
	t.Run("advances afterSeq monotonically and stops on IsClosed", func(t *testing.T) {
		h := newCourierHarness()
		call := 0
		h.relay.waitFn = func(_ context.Context, _ []byte, _ relay.Side, afterSeq uint32, wait time.Duration) (relay.Messages, error) {
			call++
			if wait != inboundWait {
				t.Errorf("wait = %v, want %v", wait, inboundWait)
			}
			if call == 1 {
				if afterSeq != 0 {
					t.Errorf("first afterSeq = %d, want 0", afterSeq)
				}
				return relay.Messages{
					Messages: []relay.Message{{Seq: 5, Body: []byte("m5")}, {Seq: 3, Body: []byte("m3")}},
					IsClosed: false,
				}, nil
			}
			if afterSeq != 5 {
				t.Errorf("second afterSeq = %d, want 5", afterSeq)
			}
			return relay.Messages{
				Messages: []relay.Message{{Seq: 6, Body: []byte("m6")}},
				IsClosed: true,
			}, nil
		}

		h.courier.readInbound(t.Context(), []byte("ch1"), relay.Displayer)
		if len(h.core.inbounds) != 3 || !bytes.Equal(h.core.inbounds[0], []byte("m5")) || !bytes.Equal(h.core.inbounds[1], []byte("m3")) || !bytes.Equal(h.core.inbounds[2], []byte("m6")) {
			t.Errorf("inbounds = %q, want [m5 m3 m6]", h.core.inbounds)
		}
	})

	t.Run("stops on ErrChannelGone", func(t *testing.T) {
		h := newCourierHarness()
		h.relay.waitFn = func(context.Context, []byte, relay.Side, uint32, time.Duration) (relay.Messages, error) {
			return relay.Messages{}, relay.ErrChannelGone
		}
		h.courier.readInbound(t.Context(), []byte("ch1"), relay.Scanner)
		if len(h.clock.waits) != 0 {
			t.Errorf("expected no backoff wait on ErrChannelGone")
		}
	})

	t.Run("retries after transient WaitMessages error and stops if Clock.Wait fails", func(t *testing.T) {
		h := newCourierHarness()
		attempts := 0
		h.relay.waitFn = func(context.Context, []byte, relay.Side, uint32, time.Duration) (relay.Messages, error) {
			attempts++
			if attempts == 1 {
				return relay.Messages{}, errors.New("temporary")
			}
			return relay.Messages{}, errors.New("still down")
		}
		waitCount := 0
		h.clock.waitFn = func(_ context.Context, d time.Duration) error {
			waitCount++
			if want := time.Duration(waitCount) * time.Second; d != want {
				t.Errorf("wait %d = %v, want %v", waitCount, d, want)
			}
			if waitCount == 1 {
				return nil
			}
			return context.Canceled
		}
		h.courier.readInbound(t.Context(), []byte("ch1"), relay.Scanner)
		if attempts != 2 || waitCount != 2 {
			t.Errorf("attempts = %d, waitCount = %d, want 2 and 2", attempts, waitCount)
		}
	})

	t.Run("stops immediately when PutLinkInbound fails", func(t *testing.T) {
		h := newCourierHarness()
		h.relay.waitFn = func(context.Context, []byte, relay.Side, uint32, time.Duration) (relay.Messages, error) {
			return relay.Messages{
				Messages: []relay.Message{{Seq: 1, Body: []byte("m1")}, {Seq: 2, Body: []byte("m2")}},
			}, nil
		}
		h.core.putInboundFn = func(context.Context, []byte) error { return errors.New("rejected") }
		h.courier.readInbound(t.Context(), []byte("ch1"), relay.Scanner)
		if len(h.core.inbounds) != 1 {
			t.Errorf("inbounds len = %d, want 1", len(h.core.inbounds))
		}
	})
}

func TestCourierExecuteLoopChannelSwitchAndCleanup(t *testing.T) {
	t.Run("handles GetLinkWork error, idle skip, channel create, send, switch, close, and stops waits on exit", func(t *testing.T) {
		h := newCourierHarness()
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		waitStarted := make(chan []byte, 4)
		waitEnded := make(chan []byte, 4)
		h.relay.waitFn = func(wctx context.Context, channelID []byte, _ relay.Side, _ uint32, _ time.Duration) (relay.Messages, error) {
			waitStarted <- bytes.Clone(channelID)
			<-wctx.Done()
			waitEnded <- bytes.Clone(channelID)
			return relay.Messages{}, wctx.Err()
		}

		coreRetryWaits := 0
		h.clock.waitFn = func(wctx context.Context, d time.Duration) error {
			if d != time.Second {
				t.Errorf("clock wait = %v, want %v", d, time.Second)
			}
			if wctx.Err() != nil {
				return wctx.Err()
			}
			coreRetryWaits++
			return nil
		}

		step := 0
		h.core.getWorkFn = func(_ context.Context, since uint64, wait time.Duration) (ports.LinkWork, error) {
			if wait != workWait {
				t.Errorf("GetLinkWork wait = %v, want %v", wait, workWait)
			}
			step++
			switch step {
			case 1:
				return ports.LinkWork{}, errors.New("transient core err")
			case 2:
				// Same version and inactive: skipped without calling carry or clock.Wait.
				return ports.LinkWork{Version: since, IsActive: false}, nil
			case 3:
				// Displayer wants channel.
				return ports.LinkWork{Version: 1, IsActive: true, WantsChannel: true}, nil
			case 4:
				// Active on created channel, sends outbound and starts inbound reader.
				return ports.LinkWork{Version: 2, IsActive: true, ChannelID: []byte("chan-created-16b"), Outbound: [][]byte{[]byte("hello")}}, nil
			case 5:
				// Wait until reader for first channel is running, then switch to a new channel (scanner side).
				select {
				case <-waitStarted:
				case <-time.After(5 * time.Second):
					t.Error("timed out waiting for first reader to start")
					cancel()
					return ports.LinkWork{}, ctx.Err()
				}
				return ports.LinkWork{Version: 3, IsActive: true, ChannelID: []byte("chan-scanner-16b"), Outbound: [][]byte{[]byte("reply")}}, nil
			case 6:
				// First channel reader must have ended before second channel started.
				select {
				case <-waitEnded:
				case <-time.After(5 * time.Second):
					t.Error("timed out waiting for first reader to end")
					cancel()
					return ports.LinkWork{}, ctx.Err()
				}
				select {
				case <-waitStarted:
				case <-time.After(5 * time.Second):
					t.Error("timed out waiting for second reader to start")
					cancel()
					return ports.LinkWork{}, ctx.Err()
				}
				// Close second channel.
				return ports.LinkWork{Version: 4, IsActive: true, ChannelID: []byte("chan-scanner-16b"), IsClosed: true}, nil
			default:
				cancel()
				return ports.LinkWork{}, ctx.Err()
			}
		}

		err := h.courier.Execute(ctx)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Execute err = %v, want context.Canceled", err)
		}

		if coreRetryWaits != 1 {
			t.Errorf("coreRetryWaits = %d, want 1 (for transient GetLinkWork error)", coreRetryWaits)
		}
		if len(h.relay.sends) != 2 {
			t.Fatalf("sends len = %d, want 2", len(h.relay.sends))
		}
		if h.relay.sends[0].to != relay.Scanner || !bytes.Equal(h.relay.sends[0].body, []byte("hello")) {
			t.Errorf("send[0] = %+v, want Scanner hello", h.relay.sends[0])
		}
		if h.relay.sends[1].to != relay.Displayer || !bytes.Equal(h.relay.sends[1].body, []byte("reply")) {
			t.Errorf("send[1] = %+v, want Displayer reply", h.relay.sends[1])
		}
		if len(h.relay.closedIDs) != 1 || !bytes.Equal(h.relay.closedIDs[0], []byte("chan-scanner-16b")) {
			t.Errorf("closedIDs = %q, want [chan-scanner-16b]", h.relay.closedIDs)
		}
	})

	t.Run("stops when carry returns false and Clock.Wait returns error", func(t *testing.T) {
		h := newCourierHarness()
		h.relay.createFn = func(context.Context) (relay.Channel, error) {
			return relay.Channel{}, errors.New("relay down")
		}
		h.core.getWorkFn = func(context.Context, uint64, time.Duration) (ports.LinkWork, error) {
			return ports.LinkWork{Version: 1, IsActive: true, WantsChannel: true}, nil
		}
		h.clock.waitFn = func(context.Context, time.Duration) error { return context.DeadlineExceeded }

		err := h.courier.Execute(t.Context())
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("Execute err = %v, want DeadlineExceeded", err)
		}
	})

	t.Run("stops when GetLinkWork fails and Clock.Wait returns error", func(t *testing.T) {
		h := newCourierHarness()
		h.core.getWorkFn = func(context.Context, uint64, time.Duration) (ports.LinkWork, error) {
			return ports.LinkWork{}, errors.New("core down")
		}
		h.clock.waitFn = func(context.Context, time.Duration) error { return context.DeadlineExceeded }

		err := h.courier.Execute(t.Context())
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("Execute err = %v, want DeadlineExceeded", err)
		}
	})
}

func TestCourier_ReadInbound_RelayFailsInARow_WaitsLongerEachTime(t *testing.T) {
	h := newCourierHarness()
	h.relay.waitFn = func(context.Context, []byte, relay.Side, uint32, time.Duration) (relay.Messages, error) {
		return relay.Messages{}, errors.New("the relay is away")
	}
	waits := 0
	h.clock.waitFn = func(context.Context, time.Duration) error {
		if waits++; waits == 4 {
			return context.Canceled
		}
		return nil
	}

	h.courier.readInbound(t.Context(), []byte("ch1"), relay.Scanner)

	for i := 1; i < len(h.clock.waits); i++ {
		if h.clock.waits[i] <= h.clock.waits[i-1] {
			t.Fatalf("waits = %v, want each longer than the one before", h.clock.waits)
		}
	}
}

func TestCourier_ReadInbound_ServerNamesAWait_WaitsIt(t *testing.T) {
	h := newCourierHarness()
	h.relay.waitFn = func(context.Context, []byte, relay.Side, uint32, time.Duration) (relay.Messages, error) {
		return relay.Messages{}, session.RateLimitedError{RetryAfter: time.Minute, Cause: errors.New("too many link calls")}
	}
	h.clock.waitFn = func(context.Context, time.Duration) error { return context.Canceled }

	h.courier.readInbound(t.Context(), []byte("ch1"), relay.Scanner)

	if len(h.clock.waits) != 1 || h.clock.waits[0] != time.Minute {
		t.Errorf("waits = %v, want the minute the server named", h.clock.waits)
	}
}

func TestCourier_Execute_CoreFailsInARow_WaitsLongerEachTime(t *testing.T) {
	h := newCourierHarness()
	h.core.getWorkFn = func(context.Context, uint64, time.Duration) (ports.LinkWork, error) {
		return ports.LinkWork{}, errors.New("the core is busy")
	}
	waits := 0
	h.clock.waitFn = func(context.Context, time.Duration) error {
		if waits++; waits == 4 {
			return context.Canceled
		}
		return nil
	}

	if err := h.courier.Execute(t.Context()); !errors.Is(err, context.Canceled) {
		t.Fatalf("Execute = %v, want the cancel of the wait", err)
	}

	for i := 1; i < len(h.clock.waits); i++ {
		if h.clock.waits[i] <= h.clock.waits[i-1] {
			t.Fatalf("waits = %v, want each longer than the one before", h.clock.waits)
		}
	}
}

func TestCourier_Execute_RelayNamesAWaitForANewChannel_WaitsIt(t *testing.T) {
	h := newCourierHarness()
	h.core.getWorkFn = func(context.Context, uint64, time.Duration) (ports.LinkWork, error) {
		return ports.LinkWork{Version: 1, IsActive: true, WantsChannel: true}, nil
	}
	h.relay.createFn = func(context.Context) (relay.Channel, error) {
		return relay.Channel{}, session.RateLimitedError{RetryAfter: time.Minute, Cause: errors.New("too many link calls")}
	}
	h.clock.waitFn = func(context.Context, time.Duration) error { return context.Canceled }

	if err := h.courier.Execute(t.Context()); !errors.Is(err, context.Canceled) {
		t.Fatalf("Execute = %v, want the cancel of the wait", err)
	}

	if len(h.clock.waits) != 1 || h.clock.waits[0] != time.Minute {
		t.Errorf("waits = %v, want the minute the server named", h.clock.waits)
	}
}

func TestCourier_AsksTheCoreForWorkFor20SecondsAndTheRelayForMessagesFor10(t *testing.T) {
	h := newCourierHarness()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	asked, once := make(chan struct{}), sync.Once{}
	h.relay.waitFn = func(context.Context, []byte, relay.Side, uint32, time.Duration) (relay.Messages, error) {
		once.Do(func() { close(asked) })
		return relay.Messages{IsClosed: true}, nil
	}
	h.core.getWorkFn = func(_ context.Context, since uint64, _ time.Duration) (ports.LinkWork, error) {
		if since == 0 {
			return ports.LinkWork{Version: 1, IsActive: true, ChannelID: []byte("chan-scanner-16b")}, nil
		}
		<-asked
		cancel()
		return ports.LinkWork{}, ctx.Err()
	}

	if err := h.courier.Execute(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("Execute = %v, want canceled", err)
	}

	if h.core.workCalls[0].wait != 20*time.Second {
		t.Errorf("the core was asked for work for %s, want 20s", h.core.workCalls[0].wait)
	}
	if len(h.relay.waitCalls) != 1 || h.relay.waitCalls[0].wait != 10*time.Second {
		t.Errorf("the relay was asked for messages %+v, want once for 10s", h.relay.waitCalls)
	}
}

func TestCourier_Execute_WaitsForTheReaderOfTheChannelBeforeItReturnsOrSwitches(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newCourierHarness()
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		var mu sync.Mutex
		ended := map[string]bool{}
		started := make(chan struct{}, 2)
		h.relay.waitFn = func(wctx context.Context, channelID []byte, _ relay.Side, _ uint32, _ time.Duration) (relay.Messages, error) {
			started <- struct{}{}
			<-wctx.Done()
			time.Sleep(20 * time.Millisecond)
			mu.Lock()
			ended[string(channelID)] = true
			mu.Unlock()
			return relay.Messages{}, wctx.Err()
		}
		var sentAfterTheFirstEnded bool
		h.relay.sendFn = func(_ context.Context, channelID []byte, _ relay.Side, _ []byte) (uint32, error) {
			if string(channelID) == "chan-second-16bb" {
				mu.Lock()
				sentAfterTheFirstEnded = ended["chan-first-16bbb"]
				mu.Unlock()
			}
			return 1, nil
		}
		h.core.getWorkFn = func(_ context.Context, since uint64, _ time.Duration) (ports.LinkWork, error) {
			switch since {
			case 0:
				return ports.LinkWork{Version: 1, IsActive: true, ChannelID: []byte("chan-first-16bbb")}, nil
			case 1:
				<-started
				return ports.LinkWork{Version: 2, IsActive: true, ChannelID: []byte("chan-second-16bb"), Outbound: [][]byte{[]byte("offer")}}, nil
			default:
				<-started
				cancel()
				return ports.LinkWork{}, ctx.Err()
			}
		}

		if err := h.courier.Execute(ctx); !errors.Is(err, context.Canceled) {
			t.Fatalf("Execute = %v, want canceled", err)
		}

		mu.Lock()
		defer mu.Unlock()
		if !sentAfterTheFirstEnded {
			t.Error("the offer went to the second channel while the reader of the first still ran, want the first reader ended")
		}
		if !ended["chan-second-16bb"] {
			t.Error("Execute returned while the reader of the second channel still ran, want it ended")
		}
	})
}

func TestCourier_Execute_CarriesNoWorkAfterTheContextEnded(t *testing.T) {
	h := newCourierHarness()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	h.core.getWorkFn = func(context.Context, uint64, time.Duration) (ports.LinkWork, error) {
		cancel()
		return ports.LinkWork{Version: 1, IsActive: true, ChannelID: []byte("chan-scanner-16b"), Outbound: [][]byte{[]byte("offer")}}, nil
	}

	if err := h.courier.Execute(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("Execute = %v, want canceled", err)
	}

	if len(h.relay.sends) != 0 {
		t.Errorf("sends = %+v, want none after the context ended", h.relay.sends)
	}
}

func TestCourier_Execute_SkipsOnlyWorkThatIsUnchangedAndInactive(t *testing.T) {
	h := newCourierHarness()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	h.relay.waitFn = func(context.Context, []byte, relay.Side, uint32, time.Duration) (relay.Messages, error) {
		return relay.Messages{IsClosed: true}, nil
	}
	works := []ports.LinkWork{
		{Version: 0, IsActive: true, ChannelID: []byte("chan-scanner-16b"), Outbound: [][]byte{[]byte("offer")}},
		{Version: 5, IsActive: false},
		{Version: 5, IsActive: false, Server: "https://other.example"},
	}
	h.core.getWorkFn = func(_ context.Context, _ uint64, _ time.Duration) (ports.LinkWork, error) {
		h.core.mu.Lock()
		step := len(h.core.workCalls) - 1
		h.core.mu.Unlock()
		if step < len(works) {
			return works[step], nil
		}
		cancel()
		return ports.LinkWork{}, ctx.Err()
	}

	if err := h.courier.Execute(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("Execute = %v, want canceled", err)
	}

	if len(h.relay.sends) != 1 {
		t.Errorf("sends = %+v, want the offer of the active work", h.relay.sends)
	}
	var since []uint64
	for _, call := range h.core.workCalls {
		since = append(since, call.since)
	}
	if !slices.Equal(since, []uint64{0, 0, 5, 5}) {
		t.Errorf("the core was asked for work since %v, want [0 0 5 5]", since)
	}
	if len(h.health.reported) != 0 {
		t.Errorf("reported = %+v, want nothing for unchanged inactive work", h.health.reported)
	}
}

func TestCourier_Execute_WaitsFromTheFirstStepAgainAfterWorkThatSucceeded(t *testing.T) {
	h := newCourierHarness()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	results := []error{errors.New("the core is busy"), errors.New("the core is busy"), nil, errors.New("the core is busy")}
	h.core.getWorkFn = func(context.Context, uint64, time.Duration) (ports.LinkWork, error) {
		h.core.mu.Lock()
		step := len(h.core.workCalls) - 1
		h.core.mu.Unlock()
		if step < len(results) {
			return ports.LinkWork{Version: uint64(step + 1)}, results[step]
		}
		cancel()
		return ports.LinkWork{}, ctx.Err()
	}
	h.clock.waitFn = func(context.Context, time.Duration) error { return nil }

	if err := h.courier.Execute(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("Execute = %v, want canceled", err)
	}

	if !slices.Equal(h.clock.waits, []time.Duration{time.Second, 2 * time.Second, time.Second}) {
		t.Errorf("waits = %v, want [1s 2s 1s]", h.clock.waits)
	}
}

func TestCourier_Carry_MakesAChannelOnlyWhenTheCoreWantsOneAndHasNone(t *testing.T) {
	for name, work := range map[string]ports.LinkWork{
		"no channel wanted":       {Version: 1, IsActive: true},
		"a channel that is there": {Version: 1, IsActive: true, WantsChannel: true, ChannelID: []byte("chan-scanner-16b")},
	} {
		h := newCourierHarness()
		var created []byte
		var current channelState

		if err := h.courier.carry(t.Context(), work, &created, &current); err != nil {
			t.Fatalf("%s: carry = %v", name, err)
		}
		stopWaits(&current)

		if h.relay.createCalls != 0 {
			t.Errorf("%s: %d channels made, want none", name, h.relay.createCalls)
		}
	}
}

func TestCourier_Carry_StartsNoReaderWithoutAChannel(t *testing.T) {
	h := newCourierHarness()
	var created []byte
	var current channelState

	if err := h.courier.carry(t.Context(), ports.LinkWork{Version: 1, IsActive: true}, &created, &current); err != nil {
		t.Fatal(err)
	}

	if current.stopWaits != nil {
		stopWaits(&current)
		t.Error("a reader started for work without a channel, want none")
	}
}

func TestCourier_Carry_ReportsAFailedSendAndStartsNoReader(t *testing.T) {
	h := newCourierHarness()
	h.relay.sendFn = func(context.Context, []byte, relay.Side, []byte) (uint32, error) { return 0, errors.New("network") }
	var created []byte
	var current channelState
	work := ports.LinkWork{Version: 1, IsActive: true, ChannelID: []byte("chan-scanner-16b"), Outbound: [][]byte{[]byte("offer")}}

	err := h.courier.carry(t.Context(), work, &created, &current)

	if err == nil {
		t.Error("carry of a failed send = nil, want the failure")
	}
	if current.stopWaits != nil {
		stopWaits(&current)
		t.Error("a reader started after a failed send, want none")
	}
}

func TestCourier_Carry_StopsTheReaderWhenTheLinkEnds(t *testing.T) {
	h := newCourierHarness()
	var created []byte
	var current channelState
	channel := []byte("chan-scanner-16b")
	if err := h.courier.carry(t.Context(), ports.LinkWork{Version: 1, IsActive: true, ChannelID: channel}, &created, &current); err != nil {
		t.Fatal(err)
	}
	reader := current.ended

	if err := h.courier.carry(t.Context(), ports.LinkWork{Version: 2, IsActive: true, ChannelID: channel, IsClosed: true}, &created, &current); err != nil {
		t.Fatal(err)
	}

	select {
	case <-reader:
	default:
		stopWaits(&current)
		t.Error("the reader still runs after the link ended, want it stopped")
	}
}

func countReaders(t *testing.T, works ...ports.LinkWork) int {
	t.Helper()
	h := newCourierHarness()
	started := make(chan struct{}, 4)
	h.relay.waitFn = func(wctx context.Context, _ []byte, _ relay.Side, _ uint32, _ time.Duration) (relay.Messages, error) {
		started <- struct{}{}
		<-wctx.Done()
		return relay.Messages{}, wctx.Err()
	}
	var created []byte
	var current channelState
	for _, work := range works {
		if err := h.courier.carry(t.Context(), work, &created, &current); err != nil {
			t.Fatal(err)
		}
	}
	readers := 0
	for {
		select {
		case <-started:
			readers++
		case <-time.After(100 * time.Millisecond):
			stopWaits(&current)
			return readers
		}
	}
}

func TestCourier_Carry_RunsOneReaderPerChannel(t *testing.T) {
	channel := []byte("chan-scanner-16b")

	readers := countReaders(t, ports.LinkWork{Version: 1, IsActive: true, ChannelID: channel}, ports.LinkWork{Version: 2, IsActive: true, ChannelID: channel})

	if readers != 1 {
		t.Errorf("%d readers for one channel, want 1", readers)
	}
}

func TestCourier_Carry_RunsNoReaderOnAClosedChannel(t *testing.T) {
	channel := []byte("chan-scanner-16b")

	readers := countReaders(t, ports.LinkWork{Version: 1, IsActive: true, ChannelID: channel, IsClosed: true}, ports.LinkWork{Version: 2, IsActive: true, ChannelID: channel})

	if readers != 0 {
		t.Errorf("%d readers for a closed channel, want none", readers)
	}
}

func TestCourier_ReadInbound_WaitsFromTheFirstStepAgainAfterAnAnswer(t *testing.T) {
	h := newCourierHarness()
	answers := []error{errors.New("the relay is away"), nil, errors.New("the relay is away")}
	h.relay.waitFn = func(context.Context, []byte, relay.Side, uint32, time.Duration) (relay.Messages, error) {
		h.relay.mu.Lock()
		step := len(h.relay.waitCalls) - 1
		h.relay.mu.Unlock()
		if step < len(answers) {
			return relay.Messages{}, answers[step]
		}
		return relay.Messages{IsClosed: true}, nil
	}
	h.clock.waitFn = func(context.Context, time.Duration) error { return nil }

	h.courier.readInbound(t.Context(), []byte("ch1"), relay.Scanner)

	if !slices.Equal(h.clock.waits, []time.Duration{time.Second, time.Second}) {
		t.Errorf("waits = %v, want [1s 1s]", h.clock.waits)
	}
}

func TestCourier_ClearsNoHealthItItDidNotRaise(t *testing.T) {
	h := newCourierHarness()
	var created []byte
	var current channelState

	if err := h.courier.carry(t.Context(), ports.LinkWork{Version: 1, IsActive: true, WantsChannel: true}, &created, &current); err != nil {
		t.Fatal(err)
	}

	if len(h.health.cleared) != 0 {
		t.Errorf("cleared = %v, want nothing", h.health.cleared)
	}
}

type countingChooser struct{ count int }

func (c *countingChooser) Execute(context.Context) error {
	c.count++
	return nil
}

func TestCourier_Carry_ChoosesTheServerOnceThisDeviceJoined(t *testing.T) {
	h := newCourierHarness()
	choose := &countingChooser{}
	h.courier.deps.Choose = choose
	var created []byte
	var current channelState
	channel := []byte("chan-scanner-16b")

	for version, isJoined := range []bool{false, true, true} {
		work := ports.LinkWork{Version: uint64(version + 1), IsActive: true, ChannelID: channel, IsJoined: isJoined}
		if err := h.courier.carry(t.Context(), work, &created, &current); err != nil {
			t.Fatal(err)
		}
	}
	stopWaits(&current)

	if choose.count != 1 {
		t.Errorf("chose %d times, want once: when this device joined the account", choose.count)
	}
}

// failingChooser cannot record the choice of the account server and counts the tries.
type failingChooser struct {
	err   error
	count int
}

func (c *failingChooser) Execute(context.Context) error {
	c.count++
	return c.err
}

func TestCourier_Carry_ReturnsAFailedChoiceAndChoosesAgainNextTime(t *testing.T) {
	h := newCourierHarness()
	readOnly := errors.New("the data folder is read-only")
	choose := &failingChooser{err: readOnly}
	h.courier.deps.Choose = choose
	var created []byte
	var current channelState
	work := ports.LinkWork{Version: 1, IsActive: true, ChannelID: []byte("chan-scanner-16b"), IsJoined: true}

	first := h.courier.carry(t.Context(), work, &created, &current)
	work.Version = 2
	second := h.courier.carry(t.Context(), work, &created, &current)
	stopWaits(&current)

	if !errors.Is(first, readOnly) || !errors.Is(second, readOnly) || choose.count != 2 {
		t.Errorf("carry = %v, then %v after %d tries; want the failure of the choice each time", first, second, choose.count)
	}
}

func TestCourier_Carry_JoinsWithoutAChoiceToRecord(t *testing.T) {
	h := newCourierHarness()
	var created []byte
	var current channelState
	work := ports.LinkWork{Version: 1, IsActive: true, ChannelID: []byte("chan-scanner-16b"), IsJoined: true}

	err := h.courier.carry(t.Context(), work, &created, &current)
	stopWaits(&current)

	if err != nil {
		t.Errorf("carry of a joined device with no choice to record = %v, want nil", err)
	}
}
