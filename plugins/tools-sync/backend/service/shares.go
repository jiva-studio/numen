package service

import (
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/receive"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/syncvault"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/unlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/wire/sharewire"
)

func newShareDeps(deps syncvault.Deps) share.Deps {
	return share.Deps{
		Shares: deps.Shares, ShareFormat: deps.ShareFormat, Revisions: deps.Revisions, RevisionFormat: deps.RevisionFormat, Chain: deps.Chain, Crypto: deps.Crypto, Identity: deps.Identity,
		Links: deps.State, States: deps.ShareStates, Clock: deps.Clock, Random: deps.Random,
	}
}

func newReceiveDeps(deps syncvault.Deps) receive.Deps {
	return receive.Deps{
		Shares: deps.Shares, ShareFormat: deps.ShareFormat, RevisionFormat: deps.ShareRevisionFormat, Opener: deps.BlobDecoder, Crypto: deps.Crypto, Box: deps.Box, Identity: deps.Identity, Host: deps.Host,
		Notes: deps.Notes, Links: deps.State, Records: deps.State, Statuses: deps.Progress, Vaults: deps.Vaults, Folders: deps.Folders, Clock: deps.Clock, Locker: deps.Locker,
	}
}

func newShares(deps syncvault.Deps) *sharewire.Shares {
	sharing := newShareDeps(deps)
	return sharewire.New(share.NewListOpenShares(sharing, deps.Host), share.NewGetShare(sharing), share.NewRemoveReader(sharing), share.NewStopShare(sharing))
}

func newReceivedShares(deps syncvault.Deps) *sharewire.ReceivedShares {
	return sharewire.NewReceivedShares(
		receive.NewListReceivedShares(newReceiveDeps(deps)),
		unlink.NewLeave(unlink.Deps{Links: deps.State, Forget: deps.Forget, Vaults: deps.Vaults, Cloud: nil, Locker: deps.Locker}),
	)
}

func newFolderSharer(deps syncvault.Deps) *sharewire.FolderSharer {
	sharing := newShareDeps(deps)
	return sharewire.NewFolderSharer(share.NewGetShare(sharing), share.NewShareFolder(sharing), deps.State)
}

func newInvitationReceiver(deps syncvault.Deps) *sharewire.InvitationReceiver {
	receiving := newReceiveDeps(deps)
	return sharewire.NewInvitationReceiver(receive.NewReadInvitation(receiving), receive.NewAcceptInvitation(receiving))
}
