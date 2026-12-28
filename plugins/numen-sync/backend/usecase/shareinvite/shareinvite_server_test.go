package shareinvite_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/relay"
	domainshare "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/synctest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/shareinvite"
)

const (
	owned  domain.VaultID = "Test"
	folder string         = "Food"
)

type world struct {
	clock  *stacktest.Clock
	server *stacktest.Server
	owner  *synctest.Computer
	sharer synctest.Invites
}

func newWorld(t *testing.T) *world {
	t.Helper()
	clock := stacktest.NewClock(stacktest.GetStart())
	server := stacktest.NewServer(t, clock)
	owner := synctest.NewFirstComputer(t, server, clock, string(owned), stacktest.NewWords(t))
	owner.Connect(t, owned)
	owner.WriteNote(owned, "Food/Soup.md", "carrots")
	if err := owner.Sync(t.Context(), owned); err != nil {
		t.Fatal(err)
	}
	return &world{clock: clock, server: server, owner: owner, sharer: owner.StartInviteCourier(t)}
}

func (w *world) newReader(t *testing.T, vault string) (*synctest.Computer, synctest.Invites) {
	t.Helper()
	reader := synctest.NewReaderComputer(t, w.server, w.clock, vault)
	return reader, reader.StartInviteCourier(t)
}

func (w *world) start(t *testing.T) shareinvite.SharedLink {
	t.Helper()
	started, err := shareinvite.NewStart(w.sharer.Deps, w.sharer.Hub).Execute(t.Context(), owned, folder)
	if err != nil {
		t.Fatal(err)
	}
	return started
}

func join(t *testing.T, deps synctest.Invites, link, device string) string {
	t.Helper()
	joined, err := shareinvite.NewJoin(deps.Deps, deps.Hub).Execute(t.Context(), link, device)
	if err != nil {
		t.Fatal(err)
	}
	return joined.ID
}

func waitPhase(t *testing.T, deps synctest.Invites, id string, want shareinvite.Phase) shareinvite.Status {
	t.Helper()
	var status shareinvite.Status
	stacktest.AwaitCondition(t, "the request to be "+string(want), func() bool {
		var err error
		status, err = shareinvite.NewGetStatus(deps.Deps, deps.Hub).Execute(id)
		return err == nil && status.Phase == want
	})
	return status
}

func (w *world) waitRequest(t *testing.T, count int) []shareinvite.Request {
	t.Helper()
	var requests []shareinvite.Request
	stacktest.AwaitCondition(t, "the requests to arrive", func() bool {
		requests = shareinvite.NewListRequests(w.sharer.Hub).Execute(t.Context())
		return len(requests) == count
	})
	return requests
}

func TestApprove_AddsTheDeviceAsReaderOfTheFolder(t *testing.T) {
	w := newWorld(t)
	reader, readerDeps := w.newReader(t, "Reader")
	started := w.start(t)
	id := join(t, readerDeps, started.Link, "Anna laptop")
	waiting := waitPhase(t, readerDeps, id, shareinvite.PhaseWaiting)
	requests := w.waitRequest(t, 1)

	if err := shareinvite.NewApprove(w.sharer.Deps, w.sharer.Hub).Execute(t.Context(), requests[0].ID, requests[0].Fingerprint); err != nil {
		t.Fatal(err)
	}

	waitPhase(t, readerDeps, id, shareinvite.PhaseReceived)
	received, err := reader.ListReceived(t.Context())
	if err != nil || len(received) != 1 || received[0].Name != folder {
		t.Fatalf("received = %+v, %v, want the folder %s", received, err, folder)
	}
	if text, ok := reader.ReadNote(received[0].VaultID, "Soup.md"); !ok || text != "carrots" {
		t.Errorf("note = %q (%v), want carrots", text, ok)
	}
	overview, err := w.owner.GetShare(t.Context(), owned, folder)
	if err != nil || len(overview.Readers) != 1 || overview.Readers[0].Label != "Anna laptop" {
		t.Errorf("readers = %+v, %v, want the device name as the label", overview.Readers, err)
	}
	if requests[0].Code != waiting.Code || requests[0].DeviceName != "Anna laptop" {
		t.Errorf("request = %+v, status = %+v, want the same code and the announced device name", requests[0], waiting)
	}
}

func TestApprove_LetsOnlyTheFirstReaderUseTheLink(t *testing.T) {
	w := newWorld(t)
	_, first := w.newReader(t, "First")
	_, second := w.newReader(t, "Second")
	readAnswer := make(chan struct{})
	first.Deps.Relay = gatedAnswerRelay{Relay: first.Deps.Relay, readAnswer: readAnswer}
	link := w.start(t).Link
	id := join(t, first, link, "First laptop")
	waitPhase(t, first, id, shareinvite.PhaseWaiting)
	request := w.waitRequest(t, 1)[0]

	if err := shareinvite.NewApprove(w.sharer.Deps, w.sharer.Hub).Execute(t.Context(), request.ID, request.Fingerprint); err != nil {
		t.Fatal(err)
	}
	close(readAnswer)
	waitPhase(t, first, id, shareinvite.PhaseReceived)

	if _, err := shareinvite.NewJoin(second.Deps, second.Hub).Execute(t.Context(), link, "Second laptop"); !errors.Is(err, domainshare.ErrLinkExpired) {
		t.Errorf("second join error = %v, want ErrLinkExpired", err)
	}
}

type gatedAnswerRelay struct {
	ports.Relay
	readAnswer <-chan struct{}
}

func (r gatedAnswerRelay) WaitMessages(ctx context.Context, id []byte, side relay.Side, after uint32, wait time.Duration) (relay.Messages, error) {
	if after > 0 {
		select {
		case <-r.readAnswer:
		case <-ctx.Done():
			return relay.Messages{}, ctx.Err()
		}
	}
	return r.Relay.WaitMessages(ctx, id, side, after, wait)
}

func TestDecline_TellsTheDeviceAndAddsNoReader(t *testing.T) {
	w := newWorld(t)
	_, readerDeps := w.newReader(t, "Reader")
	_, second := w.newReader(t, "Second")
	link := w.start(t).Link
	id := join(t, readerDeps, link, "Anna laptop")
	waitPhase(t, readerDeps, id, shareinvite.PhaseWaiting)
	requests := w.waitRequest(t, 1)

	if err := shareinvite.NewDecline(w.sharer.Deps, w.sharer.Hub).Execute(t.Context(), requests[0].ID); err != nil {
		t.Fatal(err)
	}

	waitPhase(t, readerDeps, id, shareinvite.PhaseDeclined)
	if _, err := shareinvite.NewJoin(second.Deps, second.Hub).Execute(t.Context(), link, "Second laptop"); !errors.Is(err, domainshare.ErrLinkExpired) {
		t.Errorf("second join error = %v, want ErrLinkExpired", err)
	}
	overview, err := w.owner.GetShare(t.Context(), owned, folder)
	if err != nil || len(overview.Readers) != 0 {
		t.Errorf("readers = %+v, %v, want none", overview.Readers, err)
	}
	if left := shareinvite.NewListRequests(w.sharer.Hub).Execute(t.Context()); len(left) != 0 {
		t.Errorf("requests = %+v, want none after the answer", left)
	}
}

func TestStart_ExpiresInTheLifetimeOfTheChannelAtMostADay(t *testing.T) {
	w := newWorld(t)

	started := w.start(t)

	if limit := w.clock.Now().Add(shareinvite.MaxLifetime); started.ExpiresAt.After(limit) || !started.ExpiresAt.After(w.clock.Now()) {
		t.Errorf("expires at %v, want a moment after now and within %v", started.ExpiresAt, shareinvite.MaxLifetime)
	}
}

func TestApprove_ShareTheWholeVaultWhenTheFolderIsEmpty(t *testing.T) {
	w := newWorld(t)
	reader, readerDeps := w.newReader(t, "Reader")
	started, err := shareinvite.NewStart(w.sharer.Deps, w.sharer.Hub).Execute(t.Context(), owned, "")
	if err != nil {
		t.Fatal(err)
	}
	id := join(t, readerDeps, started.Link, "Anna laptop")
	waitPhase(t, readerDeps, id, shareinvite.PhaseWaiting)
	requests := w.waitRequest(t, 1)
	if requests[0].Label != string(owned) {
		t.Errorf("request label = %q, want the vault name", requests[0].Label)
	}

	if err := shareinvite.NewApprove(w.sharer.Deps, w.sharer.Hub).Execute(t.Context(), requests[0].ID, requests[0].Fingerprint); err != nil {
		t.Fatal(err)
	}

	waitPhase(t, readerDeps, id, shareinvite.PhaseReceived)
	received, err := reader.ListReceived(t.Context())
	if err != nil || len(received) != 1 {
		t.Fatalf("received = %+v, %v, want one vault", received, err)
	}
	if text, ok := reader.ReadNote(received[0].VaultID, "Food/Soup.md"); !ok || text != "carrots" {
		t.Errorf("note = %q (%v), want carrots", text, ok)
	}
}
