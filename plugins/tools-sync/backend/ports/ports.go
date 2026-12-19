// Package ports holds the interfaces the use cases of Numen Sync need, in their own words.
package ports

import (
	"context"
	"errors"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/account"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/relay"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/subscription"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
)

// Chain is the chain of devices of the account the server stores. SendAccountChain signs in again with the chain of this
// device, which a server that lost devices of its chain takes over.
type Chain interface {
	GetAccountChain(ctx context.Context) ([]byte, error)
	SendAccountChain(ctx context.Context) error
	AppendChain(ctx context.Context, chain []byte) ([]byte, error)
}

// BlobUploader reserves room for blobs and uploads them.
type BlobUploader interface {
	ReserveBlobs(ctx context.Context, vaultID []byte, sizes []uint64) ([]transfer.BlobReservation, error)
	PutBlob(ctx context.Context, reservation transfer.BlobReservation, body []byte) error
}

// Crypto seals and opens data with the keys of the account.
type Crypto interface {
	SealData(ctx context.Context, dataContext, plain []byte) ([]byte, error)
	OpenData(ctx context.Context, dataContext, sealed []byte) ([]byte, error)
}

// Identity is the identity of this device.
type Identity interface {
	GetPublicIdentity(ctx context.Context) (session.Identity, error)
	SignAsDevice(ctx context.Context, message []byte) ([]byte, error)
}

// IdentityCreator has the host create the identity of this device where there is none.
type IdentityCreator interface {
	GetOrCreateIdentity(ctx context.Context) (session.Identity, error)
}

// Files is the files of one vault and the feed of their changes.
type Files interface {
	StatFile(ctx context.Context, path string) (domain.FileStat, error)
	Read(ctx context.Context, path string) ([]byte, domain.FileStat, error)
	Write(ctx context.Context, path string, content []byte, baseline domain.FileStat) (domain.FileStat, error)
	Create(ctx context.Context, path string, content []byte) error
	host.FileChangeLister
}

// Transfers is what the host does with the bytes of files of any kind.
type Transfers interface {
	ReadBytes(ctx context.Context, path string, start, length int64) (host.ByteRange, error)
	MoveFile(ctx context.Context, from, to string, baseline *domain.FileStat) (host.MoveFileResult, error)
	RemoveFile(ctx context.Context, path string, baseline *domain.FileStat) (host.RemoveFileResult, error)
	PlaceFile(ctx context.Context, name, path, expectedHash string, baseline *domain.FileStat) (domain.FileStat, error)
}

// Notes is what the host does with the notes of one vault in its index and its trash.
type Notes interface {
	EnsureIndexed(ctx context.Context) (host.IndexState, error)
	RemoveNotes(ctx context.Context, paths []string) ([]host.NoteRemoval, error)
}

// Store is the folder of the plugin in the store of one vault.
type Store interface {
	Read(ctx context.Context, name string) ([]byte, error)
	Write(ctx context.Context, name string, content []byte) error
	Append(ctx context.Context, name string, content []byte) error
	List(ctx context.Context) ([]host.StoreFile, error)
	Delete(ctx context.Context, name string) error
}

// Absent is the files of one vault that the device lists and does not hold.
type Absent interface{ host.AbsentFiles }

// NoteHost is the notes of the vaults of the installation.
type NoteHost interface{ GetNotes(id domain.VaultID) Notes }

// Host is the vaults of the installation.
type Host interface {
	GetVaults(ctx context.Context) ([]domain.Vault, error)
	GetFiles(id domain.VaultID) Files
	GetAbsent(id domain.VaultID) Absent
	GetTransfers(id domain.VaultID) Transfers
	Store(id domain.VaultID) Store
}

// Links keeps the link of each vault.
type Links interface {
	ReadLink(ctx context.Context, id domain.VaultID) (vaultlink.Link, error)
	// WriteLink replaces the whole link; the caller holds the lock of the vault.
	WriteLink(ctx context.Context, id domain.VaultID, link vaultlink.Link) error
	UpdateLink(ctx context.Context, id domain.VaultID, change func(*vaultlink.Link) error) error
}

// ErrPassCanceled means a pass over a vault was canceled so another operation could take the vault.
var ErrPassCanceled = errors.New("sync pass canceled")

// VaultLocker lets one pass at a time work on a vault. LockVault waits for the vault and returns the function that
// releases it. LockPass also derives a context canceled when CancelAndLock asks for the vault. CancelAndLock cancels
// any active pass on the vault before waiting for it. IsLocked reports whether a holder has the vault now.
type VaultLocker interface {
	LockVault(ctx context.Context, id domain.VaultID) (func(), error)
	LockPass(ctx context.Context, id domain.VaultID) (context.Context, func(), error)
	CancelAndLock(ctx context.Context, id domain.VaultID) (func(), error)
	IsLocked(id domain.VaultID) bool
}

// Records keeps what is known of the synced notes of each vault.
type Records interface {
	ReadRecords(ctx context.Context, id domain.VaultID) ([]transfer.FileRecord, error)
	WriteRecords(ctx context.Context, id domain.VaultID, records []transfer.FileRecord) error
}

// Status is how the last pass over a vault ended.
type Status struct {
	LastSyncedAt  time.Time
	ConflictCount int
}

// Statuses keeps the status of each vault.
type Statuses interface {
	ReadStatus(ctx context.Context, id domain.VaultID) (Status, error)
	WriteStatus(ctx context.Context, id domain.VaultID, status Status) error
}

// Sightings keeps the notes of each vault as the last look found them.
type Sightings interface {
	ReadSightings(ctx context.Context, id domain.VaultID) (map[string]note.FileSnapshot, error)
	WriteSightings(ctx context.Context, id domain.VaultID, seen map[string]note.FileSnapshot) error
}

// Absences keeps when each synced file of a vault that is gone from it was first missed, by path, in nanoseconds since
// the Unix epoch.
type Absences interface {
	ReadAbsences(ctx context.Context, id domain.VaultID) (map[string]int64, error)
	WriteAbsences(ctx context.Context, id domain.VaultID, absent map[string]int64) error
}

// Health is where the plugin says what does not work. Reporting is best effort: Report and Clear return no
// error for a host that refuses an item, and no work fails because a report did not arrive (see besthealth).
type Health interface {
	Report(ctx context.Context, item health.Item) error
	Clear(ctx context.Context, key string) error
}

// ProcessKeeper tells the host whether to keep the backend of the plugin running.
type ProcessKeeper interface {
	Keep(ctx context.Context, keep bool) error
}

// SyncChoice is whether the person chose Numen Sync on this device, for one identity at one server.
type SyncChoice interface {
	// IsChosen reports whether the account chose Numen Sync at the server of the runtime.
	IsChosen(ctx context.Context, account string) (bool, error)
	// Choose records the choice for the account. Writing a choice already recorded changes nothing.
	Choose(ctx context.Context, account string) error
	// Clear forgets the choice of the account.
	Clear(ctx context.Context, account string) error
}

// Clock reads the time and waits.
type Clock interface {
	Now() time.Time
	Wait(ctx context.Context, d time.Duration) error
}

// Jitter picks random durations.
type Jitter interface {
	// Pick returns a duration from 0 to limit, both included.
	Pick(limit time.Duration) time.Duration
}

// Subscriptions is the subscription of the account on the server.
type Subscriptions interface {
	GetSubscription(ctx context.Context) (subscription.State, error)
	ListPlans(ctx context.Context) ([]subscription.Plan, error)
	ChangePlan(ctx context.Context, plan, requestID string) (subscription.State, error)
	LinkSubscription(ctx context.Context, licenseKey string) (subscription.State, error)
	UnlinkSubscription(ctx context.Context, requestID string) (subscription.State, error)
}

// Renewals takes back the cancellation of the subscription of the account, so it renews again.
type Renewals interface {
	ResumeSubscription(ctx context.Context, requestID string) (subscription.State, error)
}

// Shop opens the checkout and billing portal for the account.
type Shop interface {
	CreateCheckout(ctx context.Context, plan, requestID string) (string, error)
	CreatePortalSession(ctx context.Context) (string, error)
}

// Head is the head of a live note of a synced vault: its path and the hash of its text.
type Head struct {
	Path string
	Hash string
}

// Epochs is the restore epoch of the server.
type Epochs interface {
	GetRestoreID(ctx context.Context) ([]byte, error)
}

// Pins keeps the key that signs the restore epochs of each server, by the address of the server.
type Pins interface {
	ReadPin(ctx context.Context, address string) ([]byte, error)
	WritePin(ctx context.Context, address string, key []byte) error
}

// EntrySightings keeps when this device first saw each device entry of the chain of the account, by the hex of the hash of the entry, in
// seconds since the Unix epoch. It reads nil when nothing was written yet.
type EntrySightings interface {
	ReadEntrySightings(ctx context.Context) (map[string]int64, error)
	WriteEntrySightings(ctx context.Context, seen map[string]int64) error
}

// Mirror keeps the pinned keys and the copies of the logs of the account in one place.
type Mirror interface {
	Pins
	Journals
}

// Journals keeps the last verified entries of the logs of the account.
type Journals interface {
	ReadJournal(ctx context.Context, kind restore.Kind) (restore.Journal, error)
	WriteJournal(ctx context.Context, journal restore.Journal) error
}

// UnrestoredFiles keeps the files of a vault a recovery could not bring back.
type UnrestoredFiles interface {
	ReadUnrestoredFiles(ctx context.Context, id domain.VaultID) ([]restore.UnrestoredFile, error)
	WriteUnrestoredFiles(ctx context.Context, id domain.VaultID, files []restore.UnrestoredFile) error
}

// Pauses reports whether the removals of a vault wait for an answer.
type Pauses interface {
	HasPending(ctx context.Context, id domain.VaultID) (bool, error)
}

// FileSide is the local file of a conflict: its hash and the stat the host gave it.
type FileSide struct {
	Hash string
	Stat domain.FileStat
}

// HeadSide is the head of a conflict: its hash and size, and Replace, which writes the head over the file at the path
// of the conflict when the file still has the baseline.
type HeadSide struct {
	Hash    string
	Size    int64
	Replace func(ctx context.Context, baseline domain.FileStat) error
}

// ConflictInput is a file both computers changed.
type ConflictInput struct {
	Vault domain.VaultID
	Path  string
	Local FileSide
	Head  HeadSide
	Day   time.Time
}

// ConflictOutcome is the paths a resolve wrote, and the path of the copy, empty when there is none.
type ConflictOutcome struct {
	Applied []string
	Copy    string
}

// HintEvent is a message of the stream: a hint of a synced vault, of the account or of a share, or a heartbeat.
type HintEvent struct {
	RemoteVaultID string
	Seq           uint64
	Account       *AccountHint
	Share         *ShareHint
}

// AccountHint names the heads of the catalog and of the chain, and whether the subscription or the stored bytes changed.
type AccountHint struct {
	CatalogVersion       uint64
	ChainLength          uint64
	IsEntitlementChanged bool
	IsUsageChanged       bool
}

// ShareHint names the head of the log and the feed of a share, and whether its owner has to give it a new key.
type ShareHint struct {
	ShareRootID   string
	LogVersion    uint64
	Seq           uint64
	IsRotationDue bool
}

// IsHeartbeat reports whether the event is a heartbeat.
func (e HintEvent) IsHeartbeat() bool {
	return e.RemoteVaultID == "" && e.Account == nil && e.Share == nil
}

// Watch is one open stream of hints.
type Watch interface {
	GetHeartbeat() time.Duration
	Receive(ctx context.Context) (HintEvent, error)
	Close() error
}

// Hints opens the stream of change hints of the account.
type Hints interface {
	Watch(ctx context.Context) (Watch, error)
}

// SignIns counts the sign-ins of this device to the sync server that succeeded.
type SignIns interface {
	// CountSignIns returns how many sign-ins succeeded so far.
	CountSignIns() uint64
	// WatchSignIn returns a channel that closes once more than count sign-ins succeeded.
	WatchSignIn(count uint64) <-chan struct{}
}

// Waker asks the sync loop to pass over a vault the server has the change seq of, or over every vault. WakeAll waits for
// the end of a backoff after failed passes; WakeAllNow, for a server that is heard again, ends it.
type Waker interface {
	WakeForSeq(vault domain.VaultID, seq uint64)
	WakeAll()
	WakeAllNow()
}

// PendingWakes is what the sync loop has to pass over: the vaults whose files changed, each vault the server named with
// the highest seq it named, and whether every vault waits for a pass.
type PendingWakes struct {
	Changed []domain.VaultID
	Hinted  map[domain.VaultID]uint64
	IsAll   bool
}

// SettleWaker asks the sync loop to look at a vault again once a change of its files is old enough to send.
type SettleWaker interface {
	WakeAt(vault domain.VaultID, at time.Time)
}

// freshReads marks a context whose reads of the snapshot go to the server.
type freshReads struct{}

// WithFreshReads returns ctx under which a read the snapshot keeps goes to the server and keeps its answer for the passes:
// a read the person asked for, or one that must see a change no hint names, as a payment or the end of a subscription.
func WithFreshReads(ctx context.Context) context.Context {
	return context.WithValue(ctx, freshReads{}, true)
}

// IsFreshAsked reports whether ctx asks the reads of the snapshot to go to the server.
func IsFreshAsked(ctx context.Context) bool {
	isAsked, isSet := ctx.Value(freshReads{}).(bool)
	return isSet && isAsked
}

// Snapshot is what this device keeps of the account between the hints of the stream: it is kept while the stream is
// open and read again once the stream names a change of it. The stream opens for it once it sent the heads of the account.
type Snapshot interface {
	OpenStream()
	CloseStream()
	ApplyAccount(hint AccountHint)
	ApplyShare(hint ShareHint)
}

// LinkWork is what the core of this device wants carried for its pending link.
type LinkWork = account.LinkWork

// LinkCore is the pending link of the core of this device, as a courier carries it.
type LinkCore interface {
	GetLinkWork(ctx context.Context, sinceVersion uint64, wait time.Duration) (account.LinkWork, error)
	SetLinkChannel(ctx context.Context, id []byte) error
	PutLinkInbound(ctx context.Context, blob []byte) error
}

// LogPosition is the head of a log that a revoke records.
type LogPosition = account.LogPosition

// ChainCore is the chain of this device that the core keeps and the courier publishes.
type ChainCore interface {
	GetChainPublish(ctx context.Context) (account.ChainPublish, error)
	PutChainPublished(ctx context.Context, accepted bool, latest []byte) error
	AdoptChain(ctx context.Context, chain []byte) error
	PutRevokeBoundaries(ctx context.Context, device []byte, boundaries []LogPosition) ([]byte, error)
}

// Relay is the link relay of the sync server.
type Relay interface {
	CreateChannel(ctx context.Context) (relay.Channel, error)
	SendMessage(ctx context.Context, channelID []byte, to relay.Side, body []byte) (uint32, error)
	WaitMessages(ctx context.Context, channelID []byte, reader relay.Side, afterSeq uint32, wait time.Duration) (relay.Messages, error)
	CloseChannel(ctx context.Context, channelID []byte) error
}

// Box opens what was sealed to the account box key of this device.
type Box interface {
	OpenBox(ctx context.Context, boxContext, sealed []byte) ([]byte, error)
}

// VaultList adds a vault to the vaults of the installation.
type VaultList interface {
	AddManagedVault(ctx context.Context, path, name, managedBy string) (domain.Vault, error)
	RemoveVault(ctx context.Context, id domain.VaultID) (string, error)
}

// Forgetter drops everything Numen Sync keeps of one vault: its store folder, the link included, and the entries of
// the files the vault lists and does not hold. The files of the vault stay.
type Forgetter interface {
	ForgetVault(ctx context.Context, id domain.VaultID) error
}

// ReceivedFolder is the folder made for a received share and the name of its vault.
type ReceivedFolder struct {
	Path string
	Name string
}

// Folders makes the folders of received shares.
type Folders interface {
	MakeReceivedFolder(ctx context.Context, name string) (ReceivedFolder, error)
}

// ShareStates keeps where this device stands with the shares it made in each vault.
type ShareStates interface {
	ReadShareStates(ctx context.Context, id domain.VaultID) ([]share.Progress, error)
	WriteShareStates(ctx context.Context, id domain.VaultID, states []share.Progress) error
}

// DeleteChallenges is where this device gets the challenge it signs to delete its account or one of its vaults.
type DeleteChallenges interface {
	GetAccountDeleteChallenge(ctx context.Context, deviceSignKey []byte) (session.Challenge, error)
	GetVaultDeleteChallenge(ctx context.Context, deviceSignKey, vaultID []byte) (session.Challenge, error)
}

// AccountData is what the server holds of the account, and the deletion of it.
type AccountData interface {
	DeleteAccount(ctx context.Context, challengeID, signature []byte) error
	ExportAccount(ctx context.Context) ([]byte, error)
}

// Deletion is whether this device deleted the cloud data of the account since its last sign-in.
type Deletion interface {
	IsDeleted() bool
	SetDeleted()
}

// CommitInput is the files to commit to a vault. VaultID names the vault on this device; a note under the folder of
// one of Shares is sealed under the key of that share.
type CommitInput struct {
	VaultID domain.VaultID
	Vault   transfer.Vault
	Files   []transfer.File
	Shares  []share.Root
}

// CommitOutcome is what became of one file. Head is the head of the file the server holds for ParentMismatch and for
// PathTaken, and ExistingFileID is the file that has the path for PathTaken. Record is what this device keeps of a
// Committed file. Failure is the error of the storage for StorageRejected.
type CommitOutcome struct {
	Path           string
	Status         transfer.CommitStatus
	FileID         []byte
	RevID          []byte
	Head           *note.StoredRevision
	ExistingFileID []byte
	Record         transfer.FileRecord
	Failure        error
}

// MoveInput is the moves to commit to a vault, with the shares of the vault, whose folders seal the metadata of the files moved into or inside them.
type MoveInput struct {
	Vault  transfer.Vault
	Moves  []transfer.Move
	Shares []share.Root
}

// PullInput is the vault, the check of the author of a revision and the shares of the vault, whose revisions open with
// the keys of the share.
type PullInput struct {
	VaultID  domain.VaultID
	IsAuthor func(deviceSignKey []byte) bool
	Shares   []share.Root
}

// IsKeyForeign reports whether the vault key of the link was sealed for another identity, so the identity of this
// device cannot open it. Any other failure is returned as it is.
func IsKeyForeign(ctx context.Context, sealer vaultlink.Sealer, link vaultlink.Link) (bool, error) {
	_, err := vaultlink.OpenKeys(ctx, sealer, link)
	if errors.Is(err, session.ErrCannotOpen) {
		return true, nil
	}
	return false, err
}
