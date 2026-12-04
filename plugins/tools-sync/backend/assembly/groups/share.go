package groups

import (
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	domainshare "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/receive"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/share/readshares"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/share/rewrap"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/share/sharelog"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/subscription"
)

// Shares are the stores, servers and sources the parts of sharing read and write through.
type Shares struct {
	Read           readshares.Deps
	ReaderChains   ports.ReaderChains
	Revisions      ports.RevisionHistory
	RevisionFormat note.RevisionFormat
	Chain          ports.Chain
	Health         ports.Health
	Clock          ports.Clock
}

// NewShareDeps returns the dependencies of the use cases of sharing: the reader of the shares, the writer of their logs,
// the rotation of their keys and the rewrap of their files, over the sources.
func (sources Shares) NewShareDeps() share.Deps {
	read := sources.Read
	reader := readshares.NewReadShares(read)
	rotation := sharelog.NewRotation(read.Random, sources.ReaderChains, sources.Health)
	writer := sharelog.NewWriter(sharelog.Deps{
		Reader: reader, Rotation: rotation, Shares: read.Shares, Format: read.ShareFormat, Crypto: read.Crypto, Identity: read.Identity, Links: read.Links,
		Clock: sources.Clock, Random: read.Random,
	})
	rewrapping := rewrap.NewRewrap(rewrap.Deps{
		Links: read.Links, Crypto: read.Crypto, Identity: read.Identity, Chain: sources.Chain, Revisions: sources.Revisions, RevisionFormat: sources.RevisionFormat,
		Random: read.Random,
	})
	return share.Deps{
		Reader: reader, Writer: writer, Rotation: rotation, Rewrap: rewrapping, Format: read.ShareFormat, States: read.States, Identity: read.Identity,
		Random: read.Random,
	}
}

// NewReadShares returns the use case that reads the shares of a vault.
func (sources Shares) NewReadShares() *readshares.ReadShares {
	return readshares.NewReadShares(sources.Read)
}

// NewShareUses returns what the share list of the backend works with; vaults gives the folders whose shares it lists.
func (sources Shares) NewShareUses(vaults share.VaultLister) (*share.ListOpenShares, *share.GetShare, *share.RemoveReader, *share.StopShare) {
	sharing := sources.NewShareDeps()
	return share.NewListOpenShares(sharing, vaults), share.NewGetShare(sharing), share.NewRemoveReader(sharing), share.NewStopShare(sharing)
}

// NewSharerUses returns what an invitation to a folder needs from sharing: the existing share of the folder, the
// creation of a new one and the links of the synced vaults.
func (sources Shares) NewSharerUses() (*share.GetShare, *share.ShareFolder, ports.Links) {
	sharing := sources.NewShareDeps()
	return share.NewGetShare(sharing), share.NewShareFolder(sharing), sources.Read.Links
}

// ReceivedShares is what the use cases of the shares other accounts give this one work with.
type ReceivedShares struct {
	Shares         ports.ShareReader
	ShareFormat    domainshare.LogFormat
	RevisionFormat note.ShareRevisionFormat
	Opener         ports.BlobOpener
	Crypto         ports.Crypto
	Box            ports.Box
	Identity       ports.Identity
	Host           ports.Host
	Notes          ports.NoteHost
	State          State
	Statuses       ports.Statuses
	Vaults         ports.VaultList
	Folders        ports.Folders
	Clock          ports.Clock
	Locker         ports.VaultLocker
}

// NewReceiveDeps returns the dependencies of the use cases of receiving.
func (g ReceivedShares) NewReceiveDeps() receive.Deps {
	return receive.Deps{
		Shares: g.Shares, ShareFormat: g.ShareFormat, RevisionFormat: g.RevisionFormat, Opener: g.Opener, Crypto: g.Crypto, Box: g.Box, Identity: g.Identity,
		Host: g.Host, Notes: g.Notes, Links: g.State, Records: g.State, Statuses: g.Statuses, Vaults: g.Vaults, Folders: g.Folders, Clock: g.Clock, Locker: g.Locker,
	}
}

// NewReceiverUses returns what an invitation from another account needs: a look at what it offers, then joining it
// into a received folder.
func (g ReceivedShares) NewReceiverUses() (*receive.ReadInvitation, *receive.AcceptInvitation) {
	receiving := g.NewReceiveDeps()
	return receive.NewReadInvitation(receiving), receive.NewAcceptInvitation(receiving)
}

// Subscription is what the use cases of the subscription of the account and its payments work with.
type Subscription struct {
	Subscriptions ports.Subscriptions
	Shop          ports.Shop
	Identity      ports.Identity
	Health        ports.Health
}

// NewReadSubscription returns the use case that reads the subscription of the account, which the warnings of a pass
// read once per pass.
func (g Subscription) NewReadSubscription() *subscription.ReadSubscription {
	return subscription.NewReadSubscription(subscription.Deps{Subscriptions: g.Subscriptions})
}

// NewWarn returns the use case that tells, once per round of sync, what the subscription means for the changes.
func (g Subscription) NewWarn() *subscription.Warn {
	return subscription.NewWarn(subscription.WarnDeps{Subscriptions: g.Subscriptions, Health: g.Health})
}

// NewSubscriptionUses returns the identity first, as the wire constructor takes it, then the use cases.
func (g Subscription) NewSubscriptionUses() (
	ports.Identity, *subscription.ReadSubscription, *subscription.ListPlans, *subscription.ChangePlan,
	*subscription.LinkSubscription, *subscription.UnlinkSubscription,
) {
	billing := subscription.Deps{Subscriptions: g.Subscriptions}
	return g.Identity, subscription.NewReadSubscription(billing), subscription.NewListPlans(billing), subscription.NewChangePlan(billing),
		subscription.NewLinkSubscription(billing), subscription.NewUnlinkSubscription(billing)
}

// NewPaymentUses returns the identity first, as the wire constructor takes it, then the use cases.
func (g Subscription) NewPaymentUses() (ports.Identity, *subscription.CreateCheckout, *subscription.CreatePortalSession) {
	shop := subscription.ShopDeps{Shop: g.Shop}
	return g.Identity, subscription.NewCreateCheckout(shop), subscription.NewCreatePortalSession(shop)
}
