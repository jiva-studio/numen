package synctest

import (
	"context"
	"crypto/rand"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/cloud"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/device"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/syncformat"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/receive"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/shareinvite"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/wire/invitewire"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/wire/sharewire"
)

const eventuallyLimit = 10 * time.Second

// Invites are the dependencies of the use cases of sharing a folder by a link, over the relay of the server of this
// computer, and the hub they share, so a link made through one set of use cases is found by the others.
type Invites struct {
	Deps shareinvite.Deps
	Hub  *shareinvite.Hub
}

func (c *Computer) NewInviteDeps() shareinvite.Deps {
	return shareinvite.Deps{
		Relay: cloud.NewRelay(c.Server.URL, c.Server.NewHTTP()), Health: c.NewHealth(), Clock: c.Clock, Jitter: NewJitter(1), Identity: c.Account,
		Device: device.Host{}, Sharing: sharewire.NewFolderSharer(share.NewGetShare(c.ShareDeps()), share.NewShareFolder(c.ShareDeps()), c.State),
		Receiving: sharewire.NewInvitationReceiver(receive.NewReadInvitation(c.ReceiveDeps()), receive.NewAcceptInvitation(c.ReceiveDeps())),
		Links:     syncformat.New(), Random: rand.Reader, Server: c.Server.URL, IsSameAddress: cloud.IsSameAddress, Choose: nil,
	}
}

func (c *Computer) StartInviteCourier(t *testing.T) Invites {
	t.Helper()
	hub := shareinvite.NewHub()
	ctx, stop := context.WithCancel(t.Context())
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		if err := shareinvite.NewCourier(hub).Execute(ctx); err != nil && ctx.Err() == nil {
			t.Error(err)
		}
	}()
	t.Cleanup(func() {
		stop()
		<-finished
	})
	return Invites{Deps: c.NewInviteDeps(), Hub: hub}
}

func (c *Computer) NewInvites(t *testing.T) *invitewire.Invites {
	t.Helper()
	invites := c.StartInviteCourier(t)
	deps, hub := invites.Deps, invites.Hub
	return invitewire.New(
		invitewire.NewLinks(shareinvite.NewStart(deps, hub), shareinvite.NewListInvitations(hub), shareinvite.NewRevoke(deps, hub)),
		invitewire.NewRequests(shareinvite.NewListRequests(hub), shareinvite.NewApprove(deps, hub), shareinvite.NewDecline(deps, hub)),
		invitewire.NewJoins(shareinvite.NewReadLink(deps), shareinvite.NewJoin(deps, hub), shareinvite.NewGetStatus(deps, hub)),
	)
}

func AwaitCondition(t *testing.T, what string, condition func() bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), eventuallyLimit)
	defer cancel()
	for !condition() {
		select {
		case <-ctx.Done():
			t.Fatalf("waited for %s and it did not happen", what)
		case <-time.After(10 * time.Millisecond):
		}
	}
}
