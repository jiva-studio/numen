package devicelink

import (
	"context"
	"slices"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
)

// GetChainPublish tells the courier which chain the server must hold.
type GetChainPublish struct {
	links     linkHold
	revokes   revokeHold
	clock     Clock
	answerers RevokeAnswerers
}

// NewGetChainPublish returns the use case that tells the courier which chain to publish.
func NewGetChainPublish(d Deps) *GetChainPublish {
	return &GetChainPublish{links: d.links, revokes: d.revokes, clock: d.clock, answerers: d.answerers}
}

// Execute returns the chain a link or a revoke waits to have accepted, or none, as the plugin pluginID sees it. A link is ready at
// once; a revoke once every enabled plugin with the permission identity:revoke answered it. IsAnswerDue tells such a plugin that
// has not answered or that declined, so it can send boundaries after a decline. StaleChainLength is set while a longer chain of the
// server waits to be adopted.
func (u *GetChainPublish) Execute(_ context.Context, pluginID string) (identitydomain.ChainPublish, error) {
	required := u.answerers.ListRevokeAnswerers()
	store, release := u.links.hold()
	defer release()
	store.expireLocked(u.clock.Now())
	revokes, releaseRevokes := u.revokes.hold()
	defer releaseRevokes()
	publish := identitydomain.ChainPublish{StaleChainLength: revokes.staleLength}
	switch link, revoke := store.current, revokes.revoke; {
	case link != nil && link.progress.Phase == identitydomain.LinkPhasePublishing:
		publish.IsPending, publish.IsReady, publish.Chain = true, true, link.chain.Bytes()
	case revoke != nil:
		answer, isAnswered := revoke.answers[pluginID]
		publish.IsPending, publish.Chain, publish.RevokedDevice = true, revoke.chain.Bytes(), revoke.device
		publish.IsReady, publish.IsBounded = revoke.isAnsweredBy(required), revoke.isBounded()
		publish.IsAnswerDue = (!isAnswered || answer.isDeclined) && slices.Contains(required, pluginID)
		publish.Progress = revoke.progress
	}
	return publish, nil
}
