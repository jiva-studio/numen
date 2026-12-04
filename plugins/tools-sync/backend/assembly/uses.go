package assembly

import (
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/accountdata"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/dropdownload"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/fetchfile"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/fetchprogress"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/listdownloads"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/shareinvite"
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

