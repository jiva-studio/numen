package assembly

import (
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/assembly/groups"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/accountdata"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/chaincourier"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/chainloop"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/dropdownload"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/droporphans"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/fetchfile"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/fetchprogress"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/finalpass"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/lifecycle"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/listdownloads"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/shareinvite"
)

// DownloadState is what the use cases of the downloads read about the vaults.
type DownloadState interface {
	ports.DownloadEntries
	ports.Records
}

// DownloadUses is the use cases of the downloads; Progress reads the runs of Fetch.
type DownloadUses struct {
	Fetch    *fetchfile.FetchFile
	Drop     *dropdownload.DropDownload
	List     *listdownloads.ListDownloads
	Progress *fetchprogress.GetFetchProgress
}

func NewDownloadUses(
	fetching groups.Fetch, host ports.Host, state DownloadState, getReceivedBytes func(header []byte, nextChunk uint64) int64,
) DownloadUses {
	fetch := fetching.NewFetchFile()
	return DownloadUses{
		Fetch:    fetch,
		Drop:     dropdownload.NewDropDownload(dropdownload.Deps{Host: host, State: state}),
		List:     listdownloads.NewListDownloads(listdownloads.Deps{Host: host, Entries: state, GetReceivedBytes: getReceivedBytes}),
		Progress: fetchprogress.NewGetFetchProgress(fetchprogress.Deps{Runs: fetch, Entries: state, GetReceivedBytes: getReceivedBytes}),
	}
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

// NewChain returns the chain loop and the choice of Numen Sync that adopts the chain of the server through the adopt of the loop.
// The loop adopts at once when hinted receives.
func NewChain(deps chaincourier.Deps, jitter ports.Jitter, signIns ports.SignIns, hinted <-chan struct{}) (*chainloop.Loop, *chaincourier.Choose) {
	adopt := chaincourier.NewAdopt(deps)
	return chainloop.NewLoop(chainloop.Deps{
		Publish: chaincourier.NewPublish(deps), Adopt: adopt, Clock: deps.Clock, Jitter: jitter, SignIns: signIns, Health: deps.Health, Hinted: hinted,
	}), chaincourier.NewChoose(deps.Choose, adopt)
}

// NewLifecycle returns the owner of the loops of the sync, whose final pass passes over the vaults of final.
func NewLifecycle(final finalpass.Deps, loops map[string]lifecycle.Loop, report func(name string, err error)) *lifecycle.Lifecycle {
	return lifecycle.NewLifecycle(lifecycle.Deps{Loops: loops, FinalPass: finalpass.NewFinalPass(final), IsUnreachable: final.IsUnreachable, Report: report})
}

func NewOrphanLoop(host ports.Host, records ports.Records, locker ports.VaultLocker, warn func(message string, err error)) *droporphans.Loop {
	return droporphans.NewLoop(droporphans.NewDropOrphans(droporphans.Deps{Host: host, Records: records, Locker: locker}), warn)
}
