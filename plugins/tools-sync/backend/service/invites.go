package service

import (
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/shareinvite"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/wire/invitewire"
)

func newInvites(deps shareinvite.Deps) *invitewire.Invites {
	return invitewire.New(
		invitewire.NewLinks(shareinvite.NewStart(deps), shareinvite.NewListInvitations(deps), shareinvite.NewRevoke(deps)),
		invitewire.NewRequests(shareinvite.NewListRequests(deps), shareinvite.NewApprove(deps), shareinvite.NewDecline(deps)),
		invitewire.NewJoins(shareinvite.NewReadLink(deps), shareinvite.NewJoin(deps), shareinvite.NewGetStatus(deps)),
	)
}
