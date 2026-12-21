package devicelink

import (
	"context"
	"fmt"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
)

// ConfirmJoin is the answer of the person on the new device to the account the host offers.
type ConfirmJoin struct {
	links  linkHold
	clock  Clock
	record IdentityRecord
}

// NewConfirmJoin returns the use case that joins the account or declines it.
func NewConfirmJoin(d Deps) *ConfirmJoin {
	return &ConfirmJoin{links: d.links, clock: d.clock, record: d.record}
}

// Execute keeps the chain and then the record when the person approves, in place of an identity whose backup is not made,
// and tells the host; a decline keeps nothing. It returns ErrNoLink when no account waits for the person, and
// ErrIdentityExists when this device holds a backed up identity.
func (u *ConfirmJoin) Execute(ctx context.Context, approve bool) error {
	store, release := u.links.hold()
	defer release()
	store.expireLocked(u.clock.Now())
	link := store.current
	if link == nil || link.progress.Role != identitydomain.LinkRoleJoiner || link.progress.Phase != identitydomain.LinkPhaseConfirmAccount {
		return identitydomain.ErrNoLink
	}
	if !approve {
		store.sendLocked(link, encodeRefuse(identitydomain.LinkReasonDeclined))
		store.endLocked(link, identitydomain.LinkPhaseFailed, identitydomain.LinkReasonDeclined)
		return nil
	}
	if err := u.record.CheckReplaceable(ctx); err != nil {
		return err
	}
	if err := link.chain.VerifyAt(u.clock.Now()); err != nil {
		return fmt.Errorf("%w: %w", identitydomain.ErrInvalidChain, err)
	}
	if err := u.record.WriteJoined(ctx, link.record, link.chain); err != nil {
		return err
	}
	store.sendLocked(link, []byte{messageDone})
	link.outbox.IsJoined = true
	store.setPhaseLocked(link, identitydomain.LinkPhaseLinked)
	return nil
}
