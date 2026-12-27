package devicelink

import (
	"testing"
	"time"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
)

func TestLinkHost_ReceivesTheEndOfALink(t *testing.T) {
	now := time.Date(2026, time.November, 22, 12, 0, 0, 0, time.UTC)
	for name, c := range map[string]struct {
		phase      identitydomain.LinkPhase
		message    byte
		body       []byte
		wantPhase  identitydomain.LinkPhase
		wantReason identitydomain.LinkReason
	}{
		"done before the person confirmed": {
			phase: identitydomain.LinkPhaseWaitingForPeer, message: messageDone, wantPhase: identitydomain.LinkPhaseWaitingForPeer,
		},
		"done after the person confirmed": {
			phase: identitydomain.LinkPhaseConfirmAccount, message: messageDone, wantPhase: identitydomain.LinkPhaseLinked,
		},
		"a rejected link": {
			phase: identitydomain.LinkPhaseWaitingForPeer, message: messageRefuse, body: []byte{1},
			wantPhase: identitydomain.LinkPhaseFailed, wantReason: identitydomain.LinkReasonDeclined,
		},
	} {
		t.Run(name, func(t *testing.T) {
			store := newLinkStore(&changeSignal{})
			link := &pendingLink{progress: identitydomain.LinkProgress{Phase: c.phase}}
			store.current = link
			host := linkHost{clock: testsupport.NewClockAt(now)}
			if err := host.receiveLocked(store, link, c.message, c.body); err != nil {
				t.Fatal(err)
			}
			if link.progress.Phase != c.wantPhase || link.progress.Reason != c.wantReason {
				t.Errorf("progress = %+v, want the phase %q and the reason %q", link.progress, c.wantPhase, c.wantReason)
			}
		})
	}
}
