package ports

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
)

// ShareLog reads the entries of a share, the chain of its owner and the seal the server keeps for the caller.
type ShareLog interface {
	GetLog(ctx context.Context, shareID []byte, sinceVersion uint64) (share.LogPage, error)
}

// ShareOwner reads and updates the member logs of an account's shares.
type ShareOwner interface {
	ShareLog
	ListOwnedShares(ctx context.Context) ([]share.Summary, error)
	AppendLogEntry(ctx context.Context, entry *share.LogEntry, seals []*share.MemberSeal, readerRevokes uint64) (bool, error)
}

// OwnedShares keeps the state of the shares of the account as a device of the owner followed their logs last.
type OwnedShares interface {
	ReadOwnedShares(ctx context.Context) ([]share.OwnedShare, error)
	WriteOwnedShares(ctx context.Context, rows []share.OwnedShare) error
}

// ShareReader reads the log and file changes of a received share.
type ShareReader interface {
	ShareLog
	GetSharePage(ctx context.Context, shareID []byte, sinceSeq uint64, limit uint32) (note.SharePage, error)
	GetShareBlob(ctx context.Context, shareID, blobID []byte) ([]byte, error)
}

// Shares reads and updates shares of both the owner and the reader.
type Shares interface {
	ShareOwner
	ShareReader
}

// ReaderChains reads the chains the server stores for the active readers of a share of the account.
type ReaderChains interface {
	GetReaderChains(ctx context.Context, shareID []byte, roots [][]byte) (share.ReaderChains, error)
}

// OpenedInvitation is an invitation for this account with the verified chain of the owner it names and the chain of
// this reader, and the received vault of its share when this device has one.
type OpenedInvitation struct {
	Invitation share.Invitation
	OwnerChain identity.Chain
	Reader     identity.Chain
	VaultID    domain.VaultID
	Link       vaultlink.Link
	IsReceived bool
}

// FollowedLog is the verified share log of an invitation and the chain of its owner the server stores.
type FollowedLog struct {
	Position   share.Position
	OwnerChain []byte
}
