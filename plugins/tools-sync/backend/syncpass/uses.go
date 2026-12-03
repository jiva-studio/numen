package syncpass

import (
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/accountdata"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/catalog"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/dropdownload"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/fetchfile"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/fetchprogress"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/listdownloads"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/listvaults"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/preview"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/receive"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/shareinvite"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/subscription"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/syncvault"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/unlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/vaultstatus"
)

// DownloadState is what the use cases of the downloads read about the vaults.
type DownloadState interface {
	ports.DownloadEntries
	ports.Records
}

// NewDownloadUses returns the fetch it is given and the use cases that drop a download, list the downloads and read
// the progress of one.
func NewDownloadUses(
	fetch *fetchfile.FetchFile, host ports.Host, state DownloadState, getReceivedBytes func(header []byte, nextChunk uint64) int64,
) (*fetchfile.FetchFile, *dropdownload.DropDownload, *listdownloads.ListDownloads, *fetchprogress.GetFetchProgress) {
	return fetch,
		dropdownload.NewDropDownload(dropdownload.Deps{Host: host, State: state}),
		listdownloads.NewListDownloads(listdownloads.Deps{Host: host, Entries: state, GetReceivedBytes: getReceivedBytes}),
		fetchprogress.NewGetFetchProgress(fetchprogress.Deps{Runs: fetch, Entries: state, GetReceivedBytes: getReceivedBytes})
}

// NewAccountUses returns the use cases that read the state of the account, delete its cloud data and export it.
func NewAccountUses(deps accountdata.Deps) (*accountdata.ReadState, *accountdata.DeleteCloudData, *accountdata.ExportAccount) {
	return accountdata.NewReadState(deps), accountdata.NewDeleteCloudData(deps), accountdata.NewExportAccount(deps)
}

// NewLinkUses returns the use cases that start a share invitation, list the invitations and revoke one.
func NewLinkUses(deps shareinvite.Deps) (*shareinvite.Start, *shareinvite.ListInvitations, *shareinvite.Revoke) {
	return shareinvite.NewStart(deps), shareinvite.NewListInvitations(deps), shareinvite.NewRevoke(deps)
}

// NewRequestUses returns the use cases that list the requests to join a share, approve one and decline one.
func NewRequestUses(deps shareinvite.Deps) (*shareinvite.ListRequests, *shareinvite.Approve, *shareinvite.Decline) {
	return shareinvite.NewListRequests(deps), shareinvite.NewApprove(deps), shareinvite.NewDecline(deps)
}

// NewJoinUses returns the use cases that read an invitation link, join by it and tell how the join stands.
func NewJoinUses(deps shareinvite.Deps) (*shareinvite.ReadLink, *shareinvite.Join, *shareinvite.GetStatus) {
	return shareinvite.NewReadLink(deps), shareinvite.NewJoin(deps), shareinvite.NewGetStatus(deps)
}

// NewShareUses returns the use cases that list the open shares, read one, remove a reader and stop a share.
func NewShareUses(deps syncvault.Deps) (*share.ListOpenShares, *share.GetShare, *share.RemoveReader, *share.StopShare) {
	sharing := NewShareDeps(deps)
	return share.NewListOpenShares(sharing, deps.Host), share.NewGetShare(sharing), share.NewRemoveReader(sharing), share.NewStopShare(sharing)
}

// NewReceivedUses returns the use cases that list the received shares and leave one.
func NewReceivedUses(deps syncvault.Deps) (*receive.ListReceivedShares, *unlink.Leave) {
	return receive.NewListReceivedShares(NewReceiveDeps(deps)),
		unlink.NewLeave(unlink.Deps{Links: deps.State, Forget: deps.Forget, Vaults: deps.Vaults, Cloud: nil, Locker: deps.Locker})
}

// NewSharerUses returns the use cases that check a folder and share it, and the links that name the vaults.
func NewSharerUses(deps syncvault.Deps) (*share.GetShare, *share.ShareFolder, ports.Links) {
	sharing := NewShareDeps(deps)
	return share.NewGetShare(sharing), share.NewShareFolder(sharing), deps.State
}

// NewReceiverUses returns the use cases that read an invitation and accept it.
func NewReceiverUses(deps syncvault.Deps) (*receive.ReadInvitation, *receive.AcceptInvitation) {
	receiving := NewReceiveDeps(deps)
	return receive.NewReadInvitation(receiving), receive.NewAcceptInvitation(receiving)
}

// NewSubscriptionUses returns the identity that tells whether the device has one, then the use cases that read the
// subscription, list the plans, change the plan, link a license key and unlink it.
func NewSubscriptionUses(deps syncvault.Deps) (
	ports.Identity, *subscription.ReadSubscription, *subscription.ListPlans, *subscription.ChangePlan,
	*subscription.LinkSubscription, *subscription.UnlinkSubscription,
) {
	billing := subscription.Deps{Subscriptions: deps.Subscriptions}
	return deps.Identity, subscription.NewReadSubscription(billing), subscription.NewListPlans(billing), subscription.NewChangePlan(billing),
		subscription.NewLinkSubscription(billing), subscription.NewUnlinkSubscription(billing)
}

// NewPaymentUses returns the identity that tells whether the device has one, then the use cases that create a
// checkout and a portal session.
func NewPaymentUses(deps syncvault.Deps) (ports.Identity, *subscription.CreateCheckout, *subscription.CreatePortalSession) {
	shop := subscription.ShopDeps{Shop: deps.Shop}
	return deps.Identity, subscription.NewCreateCheckout(shop), subscription.NewCreatePortalSession(shop)
}

// NewVaultListUses returns the use cases that list the vaults over the listing dependencies and read the status.
func NewVaultListUses(deps syncvault.Deps, listing listvaults.Deps) (*listvaults.ListVaults, *vaultstatus.GetStatus) {
	return listvaults.NewListVaults(listing),
		vaultstatus.NewGetStatus(vaultstatus.Deps{Identity: deps.Identity, Chain: deps.Chain, Host: deps.Host, Statuses: deps.Progress})
}

// NewConnectionUses returns the use cases that list the synced vaults, connect a vault and preview the connection.
func NewConnectionUses(deps syncvault.Deps, heads preview.Heads) (*catalog.ListRemoteVaults, *catalog.ConnectVault, *preview.PreviewConnect) {
	catalogDeps := NewCatalogDeps(deps)
	return catalog.NewListRemoteVaults(catalogDeps), catalog.NewConnectVault(catalogDeps), preview.NewPreviewConnect(preview.Deps{Heads: heads, Host: deps.Host})
}

// NewRemovalUses returns the use cases that stop the sync of a vault and delete a synced vault.
func NewRemovalUses(deps syncvault.Deps) (*unlink.StopSync, *catalog.DeleteCloudVault) {
	deleting := catalog.NewDeleteCloudVault(NewCatalogDeps(deps), share.NewCloseShares(NewShareDeps(deps)))
	return unlink.NewStopSync(unlink.Deps{Links: deps.State, Forget: deps.Forget, Vaults: deps.Vaults, Cloud: deleting, Locker: deps.Locker}), deleting
}
