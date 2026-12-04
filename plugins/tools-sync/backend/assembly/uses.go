package assembly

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

func NewDownloadUses(
	fetch *fetchfile.FetchFile, host ports.Host, state DownloadState, getReceivedBytes func(header []byte, nextChunk uint64) int64,
) (*fetchfile.FetchFile, *dropdownload.DropDownload, *listdownloads.ListDownloads, *fetchprogress.GetFetchProgress) {
	return fetch,
		dropdownload.NewDropDownload(dropdownload.Deps{Host: host, State: state}),
		listdownloads.NewListDownloads(listdownloads.Deps{Host: host, Entries: state, GetReceivedBytes: getReceivedBytes}),
		fetchprogress.NewGetFetchProgress(fetchprogress.Deps{Runs: fetch, Entries: state, GetReceivedBytes: getReceivedBytes})
}

func NewAccountUses(deps accountdata.Deps) (*accountdata.ReadState, *accountdata.DeleteCloudData, *accountdata.ExportAccount) {
	return accountdata.NewReadState(deps), accountdata.NewDeleteCloudData(deps), accountdata.NewExportAccount(deps)
}

func NewLinkUses(deps shareinvite.Deps, hub *shareinvite.Hub) (*shareinvite.Start, *shareinvite.ListInvitations, *shareinvite.Revoke) {
	return shareinvite.NewStart(deps, hub), shareinvite.NewListInvitations(hub), shareinvite.NewRevoke(deps, hub)
}

func NewRequestUses(deps shareinvite.Deps, hub *shareinvite.Hub) (*shareinvite.ListRequests, *shareinvite.Approve, *shareinvite.Decline) {
	return shareinvite.NewListRequests(hub), shareinvite.NewApprove(deps, hub), shareinvite.NewDecline(deps, hub)
}

func NewJoinUses(deps shareinvite.Deps, hub *shareinvite.Hub) (*shareinvite.ReadLink, *shareinvite.Join, *shareinvite.GetStatus) {
	return shareinvite.NewReadLink(deps), shareinvite.NewJoin(deps, hub), shareinvite.NewGetStatus(deps, hub)
}

func NewShareUses(deps syncvault.Deps) (*share.ListOpenShares, *share.GetShare, *share.RemoveReader, *share.StopShare) {
	sharing := NewShareDeps(deps)
	return share.NewListOpenShares(sharing, deps.Host), share.NewGetShare(sharing), share.NewRemoveReader(sharing), share.NewStopShare(sharing)
}

func NewReceivedUses(deps syncvault.Deps) (*receive.ListReceivedShares, *unlink.Leave) {
	return receive.NewListReceivedShares(NewReceiveDeps(deps)),
		unlink.NewLeave(unlink.Deps{Links: deps.State, Forget: deps.Forget, Vaults: deps.Vaults, Cloud: nil, Locker: deps.Locker})
}

func NewSharerUses(deps syncvault.Deps) (*share.GetShare, *share.ShareFolder, ports.Links) {
	sharing := NewShareDeps(deps)
	return share.NewGetShare(sharing), share.NewShareFolder(sharing), deps.State
}

func NewReceiverUses(deps syncvault.Deps) (*receive.ReadInvitation, *receive.AcceptInvitation) {
	receiving := NewReceiveDeps(deps)
	return receive.NewReadInvitation(receiving), receive.NewAcceptInvitation(receiving)
}

// NewSubscriptionUses returns the identity first, as the wire constructor takes it, then the use cases.
func NewSubscriptionUses(deps syncvault.Deps) (
	ports.Identity, *subscription.ReadSubscription, *subscription.ListPlans, *subscription.ChangePlan,
	*subscription.LinkSubscription, *subscription.UnlinkSubscription,
) {
	billing := subscription.Deps{Subscriptions: deps.Subscriptions}
	return deps.Identity, subscription.NewReadSubscription(billing), subscription.NewListPlans(billing), subscription.NewChangePlan(billing),
		subscription.NewLinkSubscription(billing), subscription.NewUnlinkSubscription(billing)
}

// NewPaymentUses returns the identity first, as the wire constructor takes it, then the use cases.
func NewPaymentUses(deps syncvault.Deps) (ports.Identity, *subscription.CreateCheckout, *subscription.CreatePortalSession) {
	shop := subscription.ShopDeps{Shop: deps.Shop}
	return deps.Identity, subscription.NewCreateCheckout(shop), subscription.NewCreatePortalSession(shop)
}

func NewVaultListUses(deps syncvault.Deps, listing listvaults.Deps) (*listvaults.ListVaults, *vaultstatus.GetStatus) {
	return listvaults.NewListVaults(listing),
		vaultstatus.NewGetStatus(vaultstatus.Deps{Identity: deps.Identity, Chain: deps.Chain, Host: deps.Host, Statuses: deps.Progress})
}

func NewConnectionUses(deps syncvault.Deps, heads preview.Heads) (*catalog.ListRemoteVaults, *catalog.ConnectVault, *preview.PreviewConnect) {
	catalogDeps := NewCatalogDeps(deps)
	return catalog.NewListRemoteVaults(catalogDeps), catalog.NewConnectVault(catalogDeps), preview.NewPreviewConnect(preview.Deps{Heads: heads, Host: deps.Host})
}

func NewRemovalUses(deps syncvault.Deps) (*unlink.StopSync, *catalog.DeleteCloudVault) {
	deleting := catalog.NewDeleteCloudVault(NewCatalogDeps(deps), share.NewCloseShares(NewShareDeps(deps)))
	return unlink.NewStopSync(unlink.Deps{Links: deps.State, Forget: deps.Forget, Vaults: deps.Vaults, Cloud: deleting, Locker: deps.Locker}), deleting
}
