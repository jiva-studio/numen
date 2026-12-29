package devicelink

import (
	"context"
	"slices"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
)

// GetChainPublish tells the courier which chain the server must hold.
type GetChainPublish struct {
	links      linkHold
	revokes    revokeHold
	revocation revocation
	answerers  RevokeAnswerers
}

// NewGetChainPublish returns the use case that tells the courier which chain to publish.
func NewGetChainPublish(d Deps) *GetChainPublish {
	return &GetChainPublish{links: d.links, revokes: d.revokes, revocation: d.getRevocation(), answerers: d.answerers}
}

// Execute returns the chain a link or a revoke waits to have accepted, or none, as the plugin pluginID sees it. A link is ready at
// once; a revoke once every enabled plugin with the permission identity:revoke answered it. Revokes go out one at a time in the order
// they were asked for, a held one after the others, each signed over the chain of this device; a revoke of a device that chain no
// longer lists as active ends. IsAnswerDue tells such a plugin that has not answered or that declined, so it can send boundaries
// after a decline. StaleChainLength is set while a longer chain of the server waits to be adopted.
func (u *GetChainPublish) Execute(ctx context.Context, pluginID string) (identitydomain.ChainPublish, error) {
	store, release := u.links.hold()
	defer release()
	store.expireLocked(u.revocation.clock.Now())
	revokes, releaseRevokes := u.revokes.hold(ctx)
	defer releaseRevokes()
	delete(revokes.offers, pluginID)
	publish := identitydomain.ChainPublish{StaleChainLength: revokes.staleLength}
	if link := store.current; link != nil && link.progress.Phase == identitydomain.LinkPhasePublishing {
		publish.IsPending, publish.IsReady, publish.Chain = true, true, link.chain.Bytes()
		return publish, nil
	}
	revoke, err := u.revocation.prepareNextLocked(ctx, revokes)
	if err != nil {
		return identitydomain.ChainPublish{}, err
	}
	if revoke == nil {
		return publish, nil
	}
	required := u.answerers.ListRevokeAnswerers()
	answer, isAnswered := revoke.answers[pluginID]
	publish.IsPending, publish.Chain, publish.RevokedDevice = true, revoke.chain.Bytes(), revoke.device
	publish.IsReady, publish.IsBounded = revoke.isAnsweredBy(required), revoke.isBounded()
	publish.IsAnswerDue = (!isAnswered || answer.isDeclined) && slices.Contains(required, pluginID)
	publish.Progress = revoke.progress
	if publish.IsReady {
		revokes.offers[pluginID] = revokeOffer{device: revoke.device, chain: revoke.chain}
	}
	return publish, nil
}
