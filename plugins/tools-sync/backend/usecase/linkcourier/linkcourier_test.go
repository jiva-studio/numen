package linkcourier_test

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	syncclient "github.com/jiva-studio/numen/libs/shared/syncprotocol/client"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/relay"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/cloud"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/synctest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/linkcourier"
)

type run struct {
	computer *synctest.Computer
	relay    *syncclient.LinkClient
	stop     context.CancelFunc
	done     chan error
	finished chan struct{}
}

// realClock waits in real time: the relay of the server limits channels by the minute, and the courier retries after a refusal.
type realClock struct{}

func (realClock) Now() time.Time { return time.Now() }

func (realClock) Wait(ctx context.Context, d time.Duration) error {
	select {
	case <-time.After(d):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func createChannel(t *testing.T, relay *syncclient.LinkClient) syncclient.LinkChannel {
	t.Helper()
	retry := time.NewTicker(2 * time.Second)
	defer retry.Stop()
	for {
		channel, err := relay.CreateChannel(t.Context())
		if errors.Is(err, syncprotocol.ErrRateLimited) {
			select {
			case <-retry.C:
			case <-t.Context().Done():
				t.Fatal(err)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { closeChannel(t, relay, channel.ID) })
		return channel
	}
}

func closeChannel(t *testing.T, relay *syncclient.LinkClient, id []byte) {
	t.Helper()
	if err := relay.CloseChannel(context.WithoutCancel(t.Context()), id); err != nil && !errors.Is(err, syncprotocol.ErrChannelGone) {
		t.Logf("close a channel of the test: %v", err)
	}
}

func waitChannel(t *testing.T, r *run) []byte {
	t.Helper()
	id, err := r.computer.Fake.WaitLinkChannel(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeChannel(t, r.relay, id) })
	return id
}

func newRun(t *testing.T, serverURLOf func(*synctest.Server) string) *run {
	t.Helper()
	clock := synctest.NewClock(synctest.GetStart())
	server := synctest.NewServer(t, clock)
	computer := synctest.NewFirstComputer(t, server, clock, "Test", synctest.NewWords(t))
	deps := computer.LinkDeps()
	deps.Clock = realClock{}
	relay := syncclient.NewLinkClient(server.URL, http.DefaultClient)
	if serverURLOf != nil {
		deps.Relay = cloud.NewRelay(serverURLOf(server), http.DefaultClient)
	}
	ctx, stop := context.WithCancel(t.Context())
	done, finished := make(chan error, 1), make(chan struct{})
	go func() {
		done <- linkcourier.NewCourier(deps).Execute(ctx)
		close(finished)
	}()
	t.Cleanup(func() {
		stop()
		<-finished
	})
	return &run{computer: computer, relay: relay, stop: stop, done: done, finished: finished}
}

func TestExecute_CreatesChannelWhenCoreRequestsOneAndReturnsIt(t *testing.T) {
	t.Parallel()
	r := newRun(t, nil)
	if err := r.computer.Fake.ShowLink(); err != nil {
		t.Fatal(err)
	}

	id := waitChannel(t, r)

	if len(id) != 16 {
		t.Fatalf("channel = %x, want a 16 byte id from the relay", id)
	}
	if _, err := r.relay.SendMessage(t.Context(), id, syncclient.LinkSideScanner, []byte("hello")); err != nil {
		t.Errorf("the channel the core got is not one of the relay: %v", err)
	}
}

func TestExecute_PostsCoreOutputToOtherSideOfChannel(t *testing.T) {
	t.Parallel()
	r := newRun(t, nil)
	if err := r.computer.Fake.ShowLink(); err != nil {
		t.Fatal(err)
	}
	id := waitChannel(t, r)
	if err := r.computer.Fake.QueueLinkOutbound([]byte("sealed blob")); err != nil {
		t.Fatal(err)
	}

	got, err := r.relay.WaitMessages(t.Context(), id, syncclient.LinkSideScanner, 0, 10*time.Second)

	if err != nil || len(got.Messages) != 1 || !bytes.Equal(got.Messages[0].Body, []byte("sealed blob")) {
		t.Errorf("the scanner reads %+v, %v, want the blob of the core", got, err)
	}
}

func TestExecute_PassesWhatTheOtherSidePostsToTheCore(t *testing.T) {
	t.Parallel()
	r := newRun(t, nil)
	if err := r.computer.Fake.ShowLink(); err != nil {
		t.Fatal(err)
	}
	id := waitChannel(t, r)
	if _, err := r.relay.SendMessage(t.Context(), id, syncclient.LinkSideDisplayer, []byte("from the scanner")); err != nil {
		t.Fatal(err)
	}

	got, err := r.computer.Fake.WaitLinkInbound(t.Context())

	if err != nil || !bytes.Equal(got, []byte("from the scanner")) {
		t.Errorf("the core got %q, %v, want the blob of the scanner", got, err)
	}
}

func TestExecute_ClosesTheChannelWhenTheCoreEndsTheLink(t *testing.T) {
	t.Parallel()
	r := newRun(t, nil)
	if err := r.computer.Fake.ShowLink(); err != nil {
		t.Fatal(err)
	}
	id := waitChannel(t, r)
	if err := r.computer.Fake.CloseLink(); err != nil {
		t.Fatal(err)
	}

	synctest.WaitUntil(t, "the relay to close the channel of the ended link", func() bool {
		_, err := r.relay.SendMessage(t.Context(), id, syncclient.LinkSideScanner, []byte("x"))
		return err != nil
	})
}

func TestExecute_ReportsLinkNeedsSyncServerWhenRelayIsMissing(t *testing.T) {
	t.Parallel()
	r := newRun(t, func(*synctest.Server) string { return "http://127.0.0.1:1" })
	if err := r.computer.Fake.ShowLink(); err != nil {
		t.Fatal(err)
	}

	synctest.WaitUntil(t, "the item \"Linking needs the sync server\"", func() bool { return r.computer.HasItem("Linking needs the sync server") })
}

func TestExecute_StopsWhenTheContextEnds(t *testing.T) {
	t.Parallel()
	r := newRun(t, nil)
	r.stop()
	if err := <-r.done; err != nil && !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v, want nil or the cancellation", err)
	}
}

func waitHealthKey(t *testing.T, r *run, key string) bool {
	t.Helper()
	poll := time.NewTicker(50 * time.Millisecond)
	defer poll.Stop()
	deadline := time.After(5 * time.Second)
	for !r.computer.HasItemKey(key) {
		select {
		case <-poll.C:
		case <-deadline:
			return false
		}
	}
	return true
}

func TestExecute_SendsNothingOfALinkWhoseQRCodeNamesAnotherServer(t *testing.T) {
	t.Parallel()
	r := newRun(t, nil)
	channel := createChannel(t, r.relay)
	if err := r.computer.Fake.ScanLink(channel.ID, "https://other.example.org"); err != nil {
		t.Fatal(err)
	}
	if err := r.computer.Fake.QueueLinkOutbound([]byte("sealed blob")); err != nil {
		t.Fatal(err)
	}

	if !waitHealthKey(t, r, "link-other-server") {
		t.Fatalf("health = %+v, want the item that names another server", r.computer.Health.List())
	}
	got, err := r.relay.WaitMessages(t.Context(), channel.ID, syncclient.LinkSideDisplayer, 0, 200*time.Millisecond)
	if err != nil || len(got.Messages) != 0 {
		t.Errorf("the relay holds %+v, %v, want nothing posted for another server", got, err)
	}
}

func TestExecute_SendsALinkWhoseQRCodeNamesTheServerOfTheDevice(t *testing.T) {
	t.Parallel()
	r := newRun(t, nil)
	channel := createChannel(t, r.relay)
	if err := r.computer.Fake.ScanLink(channel.ID, r.computer.Server.URL); err != nil {
		t.Fatal(err)
	}
	if err := r.computer.Fake.QueueLinkOutbound([]byte("sealed blob")); err != nil {
		t.Fatal(err)
	}

	got, err := r.relay.WaitMessages(t.Context(), channel.ID, syncclient.LinkSideDisplayer, 0, 10*time.Second)

	if err != nil || len(got.Messages) != 1 || !bytes.Equal(got.Messages[0].Body, []byte("sealed blob")) {
		t.Errorf("the displayer reads %+v, %v, want the blob of the core", got, err)
	}
}

type lingeringRelay struct {
	ports.Relay
	waiting chan struct{}
	release chan struct{}
}

func (l lingeringRelay) WaitMessages(ctx context.Context, _ []byte, _ relay.Side, _ uint32, _ time.Duration) (relay.Messages, error) {
	close(l.waiting)
	<-ctx.Done()
	<-l.release
	return relay.Messages{}, ctx.Err()
}

func TestExecute_ReturnsOnlyAfterTheWaitForMessagesEnded(t *testing.T) {
	clock := synctest.NewClock(synctest.GetStart())
	server := synctest.NewServer(t, clock)
	computer := synctest.NewFirstComputer(t, server, clock, "Test", synctest.NewWords(t))
	deps := computer.LinkDeps()
	relay := lingeringRelay{Relay: deps.Relay, waiting: make(chan struct{}), release: make(chan struct{})}
	deps.Relay = relay
	ctx, stop := context.WithCancel(t.Context())
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		if err := linkcourier.NewCourier(deps).Execute(ctx); err != nil && !errors.Is(err, context.Canceled) {
			t.Error(err)
		}
	}()
	if err := computer.Fake.ShowLink(); err != nil {
		t.Fatal(err)
	}
	if _, err := computer.Fake.WaitLinkChannel(t.Context()); err != nil {
		t.Fatal(err)
	}
	<-relay.waiting

	stop()

	select {
	case <-finished:
		t.Fatal("Execute returned while the wait for messages still ran")
	case <-time.After(200 * time.Millisecond):
	}
	close(relay.release)
	<-finished
}
