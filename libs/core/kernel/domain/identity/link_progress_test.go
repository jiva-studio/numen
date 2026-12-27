package identity_test

import (
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
)

func TestLinkProgress_ExpiresTenMinutesAfterItStartedUnlessItEnded(t *testing.T) {
	t.Parallel()
	started := time.Date(2026, 9, 3, 11, 4, 5, 0, time.UTC)
	for phase, isEnded := range map[identity.LinkPhase]bool{
		identity.LinkPhaseWaitingForChannel: false,
		identity.LinkPhaseConfirmAccount:    false,
		identity.LinkPhaseLinked:            true,
		identity.LinkPhaseFailed:            true,
		identity.LinkPhaseCanceled:          true,
	} {
		progress := identity.LinkProgress{Phase: phase, StartedAt: started}
		if got := progress.IsEnded(); got != isEnded {
			t.Errorf("%s: IsEnded = %v, want %v", phase, got, isEnded)
		}
		if progress.IsExpired(started.Add(10*time.Minute - time.Nanosecond)) {
			t.Errorf("%s: expired before ten minutes", phase)
		}
		if got := progress.IsExpired(started.Add(10 * time.Minute)); got == isEnded {
			t.Errorf("%s: IsExpired at ten minutes = %v, want %v", phase, got, !isEnded)
		}
	}
}

func TestLinkOutbox_AcknowledgeDropsTheBlobsUpToTheVersion(t *testing.T) {
	t.Parallel()
	outbox := identity.LinkOutbox{IsClosed: true, Items: []identity.LinkBlob{
		{Version: 1, Blob: []byte("first")}, {Version: 2, Blob: []byte("second")}, {Version: 3, Blob: []byte("third")},
	}}

	outbox.Acknowledge(2)

	work := outbox.GetWork(3)
	if len(work.Outbound) != 1 || string(work.Outbound[0]) != "third" || work.Version != 3 {
		t.Errorf("work = %+v, want the third blob only", work)
	}
	if !work.IsActive {
		t.Error("a closed link with a blob left is not active")
	}
	outbox.Acknowledge(3)
	if outbox.GetWork(3).IsActive {
		t.Error("a closed link without blobs is active")
	}
}

func TestLinkOutbox_GetWorkCopiesTheChannelAndTheBlobs(t *testing.T) {
	t.Parallel()
	outbox := identity.LinkOutbox{ChannelID: []byte("channel"), Items: []identity.LinkBlob{{Version: 1, Blob: []byte("blob")}}}

	work := outbox.GetWork(1)
	work.ChannelID[0], work.Outbound[0][0] = 'x', 'x'

	if !work.IsActive {
		t.Error("an open link is not active")
	}
	if again := outbox.GetWork(1); !slices.Equal(again.ChannelID, []byte("channel")) || !slices.Equal(again.Outbound[0], []byte("blob")) {
		t.Errorf("a change of the answer changed the outbox: %+v", again)
	}
}
