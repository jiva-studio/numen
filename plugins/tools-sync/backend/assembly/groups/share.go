package groups

import (
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	domainshare "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/identitysetup"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/receive"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/receive/invitation"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/receive/shareapply"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/receive/sharepull"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/receive/shareverify"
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
	Metas          ports.Metas
	Entries        ports.ShareEntries
	Health         ports.Health
	Clock          ports.Clock
}

// NewShareDeps returns the dependencies of the use cases of sharing: the reader of the shares, the writer of their logs,
// the rotation of their keys and the rewrap of their files, over the sources.
func (sources Shares) NewShareDeps() share.Deps {
	read := sources.Read
	reader := readshares.NewReadShares(read)
	rotation := sharelog.NewRotation(read.Random, sources.Entries, sources.ReaderChains, sources.Health)
	writer := sharelog.NewWriter(sharelog.Deps{
		Reader: reader, Rotation: rotation, Shares: read.Shares, Format: read.ShareFormat, Crypto: read.Crypto, Entries: sources.Entries, Identity: read.Identity, Links: read.Links,
		Clock: sources.Clock, Random: read.Random,
	})
	rewrapping := rewrap.NewRewrap(rewrap.Deps{
		Links: read.Links, Crypto: read.Crypto, Identity: read.Identity, Chain: sources.Chain, Revisions: sources.Revisions, RevisionFormat: sources.RevisionFormat,
		Metas: sources.Metas, Random: read.Random,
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

// ShareUses is what the share list of the backend works with.
type ShareUses struct {
	List   *share.ListOpenShares
	Get    *share.GetShare
	Remove *share.RemoveReader
	Stop   *share.StopShare
}

// NewShareUses returns what the share list of the backend works with; vaults gives the folders whose shares it lists.
func (sources Shares) NewShareUses(vaults share.VaultLister) ShareUses {
	sharing := sources.NewShareDeps()
	return ShareUses{
		List: share.NewListOpenShares(sharing, vaults), Get: share.NewGetShare(sharing), Remove: share.NewRemoveReader(sharing), Stop: share.NewStopShare(sharing),
	}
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
	Openers        ports.ShareOpeners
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
	invitations := invitation.NewReader(invitation.Deps{
		Identity: g.Identity, Host: g.Host, Links: g.State, Shares: g.Shares, Box: g.Box, Codec: g.Openers.Logs, ShareFormat: g.ShareFormat,
	})
	return receive.Deps{
		Identity: g.Identity, Host: g.Host, Links: g.State, Statuses: g.Statuses, Invitations: invitations, Pull: g.NewPullShare(), Crypto: g.Crypto,
		Folders: g.Folders, Vaults: g.Vaults, Locker: g.Locker, Clock: g.Clock, Codec: g.Openers.Logs,
	}
}

// NewPullShare returns the use case that brings the files of a received share into its vault.
func (g ReceivedShares) NewPullShare() *sharepull.PullShare {
	return sharepull.NewPullShare(sharepull.Deps{
		Shares: g.Shares, ShareFormat: g.ShareFormat, RevisionFormat: g.RevisionFormat, Crypto: g.Crypto, Box: g.Box, Codec: g.Openers.Logs, Identity: g.Identity,
		Links: g.State, Records: g.State, Runs: shareRuns{group: g},
	})
}

// shareRuns builds the applier of each pull of a received share over what the pull read.
type shareRuns struct {
	group ReceivedShares
}

// Build returns the applier of one pull, which verifies the changes against the share log the pull followed.
func (b shareRuns) Build(state sharepull.RunState) sharepull.Applier {
	g := b.group
	verifier := shareverify.NewVerifier(g.RevisionFormat, g.Openers.Files.Metas, shareverify.Share{
		RootID: state.ShareRootID, VaultID: state.Received.VaultID, Epoch: state.Received.Epoch, Authors: state.Authors, Keys: state.Keys,
	})
	return shareapply.NewApplier(
		shareapply.Deps{Files: g.Host.GetFiles(state.VaultID), Notes: g.Notes, Blobs: g.Shares, Opener: g.Openers.Files.Blobs, Records: g.State},
		shareapply.Target{VaultID: state.VaultID, ShareRootID: state.ShareRootID, Received: state.Received}, verifier, state.Records, state.Progress,
	)
}

// NewReceiverUses returns what an invitation from another account needs: a look at what it offers, then joining it
// into a received folder.
func (g ReceivedShares) NewReceiverUses() (*receive.ReadInvitation, *receive.AcceptInvitation) {
	receiving := g.NewReceiveDeps()
	return receive.NewReadInvitation(receiving), receive.NewAcceptInvitation(receiving)
}

// Subscription is what the use cases of the subscription of the account and its payments work with. Choose is optional:
// it records the choice of Numen Sync when the person opens the plans, buys a plan or links a key.
type Subscription struct {
	Subscriptions ports.Subscriptions
	Renewals      ports.Renewals
	Shop          ports.Shop
	Identity      ports.Identity
	Health        ports.Health
	Choose        subscription.Chooser
	Creator       identitysetup.Creator
}

// NewReadSubscription returns the use case that reads the subscription of the account, which the warnings of a pass
// read once per pass.
func (g Subscription) NewReadSubscription() *subscription.ReadSubscription {
	return subscription.NewReadSubscription(subscription.Deps{Subscriptions: g.Subscriptions, Choose: nil})
}

// NewWarn returns the use case that tells, once per round of sync, what the subscription means for the changes.
func (g Subscription) NewWarn() *subscription.Warn {
	return subscription.NewWarn(subscription.WarnDeps{Subscriptions: g.Subscriptions, Health: g.Health})
}

// SubscriptionUses is the identity of the account and the use cases of its subscription.
type SubscriptionUses struct {
	Identity ports.Identity
	Read     *subscription.ReadSubscription
	List     *subscription.ListPlans
	Change   *subscription.ChangePlan
	Link     *subscription.LinkSubscription
	Unlink   *subscription.UnlinkSubscription
}

// NewGetOrCreate returns the use case that creates the identity where there is none and reads whether its backup is made.
func (g Subscription) NewGetOrCreate() *identitysetup.GetOrCreate {
	return identitysetup.NewGetOrCreate(g.Creator)
}

// NewSubscriptionUses returns the identity and the use cases of the subscription.
func (g Subscription) NewSubscriptionUses() SubscriptionUses {
	billing, choosing := subscription.Deps{Subscriptions: g.Subscriptions, Choose: nil}, subscription.Deps{Subscriptions: g.Subscriptions, Choose: g.Choose}
	return SubscriptionUses{
		Identity: g.Identity, Read: subscription.NewReadSubscription(billing), List: subscription.NewListPlans(choosing),
		Change: subscription.NewChangePlan(billing), Link: subscription.NewLinkSubscription(choosing), Unlink: subscription.NewUnlinkSubscription(billing),
	}
}

// PaymentUses is the identity of the account and the use cases that open a page of the server or resume a subscription.
type PaymentUses struct {
	Identity ports.Identity
	Checkout *subscription.CreateCheckout
	Portal   *subscription.CreatePortalSession
	Resume   *subscription.ResumeSubscription
}

// NewPaymentUses returns the identity and the payment use cases.
func (g Subscription) NewPaymentUses() PaymentUses {
	return PaymentUses{Identity: g.Identity, Checkout: subscription.NewCreateCheckout(subscription.ShopDeps{Shop: g.Shop, Choose: g.Choose}),
		Portal: subscription.NewCreatePortalSession(subscription.ShopDeps{Shop: g.Shop, Choose: nil}), Resume: subscription.NewResumeSubscription(g.Renewals)}
}
