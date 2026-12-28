package ports

import (
	"context"
	"io"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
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
	// GetShareBlob returns a whole blob of the size, at most note.BigFileLimit bytes.
	GetShareBlob(ctx context.Context, shareID, blobID []byte, size int64) ([]byte, error)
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

// Metas seals and opens the metadata of a revision under the key of its vault or of its share.
type Metas interface {
	SealVaultMeta(random io.Reader, vaultKey [32]byte, vaultID, fileID []byte, meta note.Meta) ([]byte, error)
	OpenVaultMeta(vaultKey [32]byte, vaultID, fileID, sealed []byte) (note.Meta, error)
	SealShareMeta(random io.Reader, key [32]byte, shareID, fileID []byte, epoch uint32, meta note.Meta) ([]byte, error)
	OpenShareMeta(key [32]byte, shareID, fileID []byte, epoch uint32, sealed []byte) (note.Meta, error)
}

// ShareEntries seals and encodes what the owner writes into an entry of a share log.
type ShareEntries interface {
	SealBody(random io.Reader, key [32]byte, shareID []byte, epoch uint32, body share.Body) ([]byte, error)
	SealPreviousKey(random io.Reader, newer, older [32]byte, shareID []byte, epoch uint32) ([]byte, error)
	EncodeOwnerBody(body share.OwnerBody) ([]byte, error)
}

// OwnerPositions seals and opens what the owner knows of a share log.
type OwnerPositions interface {
	SealOwnerPosition(random io.Reader, key [32]byte, shareID []byte, position share.OwnerPosition) ([]byte, error)
	OpenOwnerPosition(key [32]byte, shareID, sealed []byte) (share.OwnerPosition, error)
}

// ShareLinks encodes and reads the messages two devices of a link send and the links a folder is shared by.
type ShareLinks interface {
	EncodeLinkMessage(message share.LinkMessage) []byte
	DecodeLinkMessage(raw []byte) (share.LinkMessage, error)
	NewLink(invitation share.LinkInvitation) (string, error)
	ParseLink(text string) (share.LinkInvitation, error)
}

// Openers are what the bodies and the metadata of the files a server serves are opened with.
type Openers struct {
	Blobs BlobOpener
	Metas Metas
}

// ShareOpeners are what the files and the log of a share a server serves are opened with.
type ShareOpeners struct {
	Files Openers
	Logs  share.LogCodec
}
