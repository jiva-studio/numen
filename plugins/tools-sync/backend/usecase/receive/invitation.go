package receive

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/shared/identity"
	domainshare "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/receive/sharelog"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/receive/sharepull"
)

func getStatus(result restore.PullResult, now time.Time) ports.Status {
	return ports.Status{LastSyncedAt: now, ConflictCount: len(result.Conflicts)}
}

// openedInvitation is an invitation that is for this account, with the chain of the owner it names, verified.
type openedInvitation struct {
	invitation domainshare.Invitation
	ownerChain identity.Chain
	reader     identity.Chain
}

// followedLog is the share log of an invitation, verified, and the chain of the owner the server stores.
type followedLog struct {
	position   domainshare.Position
	ownerChain []byte
}

// invitations reads invitations against the identity of this account and the share logs they name.
type invitations struct {
	identity ports.Identity
	host     ports.Host
	links    ports.Links
	shares   ports.ShareReader
	log      sharelog.Follower
}

func newInvitations(deps sharepull.Deps) invitations {
	return invitations{
		identity: deps.Identity, host: deps.Host, links: deps.Links, shares: deps.Shares, log: sharelog.NewFollower(deps.Box, deps.ShareFormat),
	}
}

func (b invitations) open(ctx context.Context, text string) (openedInvitation, error) {
	invitation, err := domainshare.ParseInvitation(text)
	if err != nil {
		return openedInvitation{}, err
	}
	own, err := b.identity.GetPublicIdentity(ctx)
	if err != nil {
		return openedInvitation{}, err
	}
	reader, err := identity.ParseChain(own.Chain)
	if err != nil {
		return openedInvitation{}, err
	}
	if reader.Root().Fingerprint() != invitation.ReaderFingerprint {
		return openedInvitation{}, domainshare.ErrNotForThisAccount
	}
	ownerChain, err := identity.ParseChain(invitation.OwnerChain)
	if err != nil {
		return openedInvitation{}, fmt.Errorf("%w: %w", domainshare.ErrBadCode, err)
	}
	return openedInvitation{invitation: invitation, ownerChain: ownerChain, reader: reader}, nil
}

func (b invitations) findReceivedLink(ctx context.Context, shareID []byte) (domain.VaultID, vaultlink.Link, bool, error) {
	vaults, err := b.host.GetVaults(ctx)
	if err != nil {
		return "", vaultlink.Link{}, false, err
	}
	for _, vault := range vaults {
		link, isReceived, err := sharepull.ReadReceivedLink(ctx, b.links, vault.ID)
		if err != nil {
			return "", vaultlink.Link{}, false, err
		}
		if isReceived && link.Received.ShareRootID == hex.EncodeToString(shareID) {
			return vault.ID, link, true, nil
		}
	}
	return "", vaultlink.Link{}, false, nil
}

func (b invitations) follow(ctx context.Context, o openedInvitation) (followedLog, error) {
	page, err := b.shares.GetLog(ctx, o.invitation.ShareRootID, 0)
	if errors.Is(err, domainshare.ErrNoShare) {
		return followedLog{}, domainshare.ErrUnknownShare
	}
	if err != nil {
		return followedLog{}, err
	}
	chain := page.OwnerChain
	position, _, err := b.log.Follow(ctx, sharelog.Request{
		ShareRootID: o.invitation.ShareRootID, Reader: o.reader.Root().Sign, StoredChain: o.invitation.OwnerChain, ServedChain: chain,
		Entries: page.Entries, Seal: page.Seal,
		From: domainshare.Position{VaultID: nil, Version: 0, HeadID: [32]byte{}, Epoch: 0, Commitment: nil, Keys: nil, Name: "", IsActive: false, IsEnded: false},
	})
	if err != nil {
		return followedLog{}, err
	}
	if position.IsEnded {
		return followedLog{}, domainshare.ErrEnded
	}
	if !position.IsActive {
		return followedLog{}, domainshare.ErrUnknownShare
	}
	return followedLog{position: position, ownerChain: chain}, nil
}

// Preview is what a reader sees of an invitation before it accepts.
type Preview struct {
	ShareName        string
	OwnerFingerprint string
	IsForThisAccount bool
	IsReceived       bool
}

// ReadInvitation shows what an invitation offers.
type ReadInvitation struct{ invitations }

// NewReadInvitation returns the use case over the dependencies.
func NewReadInvitation(deps Deps) *ReadInvitation { return &ReadInvitation{invitations: newInvitations(deps.Pull)} }

// Execute verifies the invitation and the share log it names, and stores nothing. An invitation for another account
// is ErrNotForThisAccount.
func (u *ReadInvitation) Execute(ctx context.Context, text string) (Preview, error) {
	o, err := u.open(ctx, text)
	if err != nil {
		return Preview{}, err
	}
	_, link, isReceived, err := u.findReceivedLink(ctx, o.invitation.ShareRootID)
	if err != nil {
		return Preview{}, err
	}
	if isReceived && !bytes.Equal(link.Received.OwnerRoot, o.ownerChain.Root().Sign) {
		return Preview{}, domainshare.ErrOwnerChanged
	}
	read, err := u.follow(ctx, o)
	if err != nil && !(isReceived && errors.Is(err, domainshare.ErrEnded)) {
		return Preview{}, err
	}
	name := read.position.Name
	if name == "" && isReceived {
		name = link.Received.Name
	}
	return Preview{
		ShareName: domainshare.CleanName(name), OwnerFingerprint: o.ownerChain.Root().Fingerprint().String(),
		IsForThisAccount: true, IsReceived: isReceived && !link.Received.IsEnded,
	}, nil
}

type AcceptedShare struct {
	VaultID domain.VaultID
	Name    string
}

// AcceptInvitation receives the folder of an invitation as a vault of this computer.
type AcceptInvitation struct {
	invitations
	crypto   ports.Crypto
	folders  ports.Folders
	vaults   ports.VaultList
	locker   ports.VaultLocker
	statuses ports.Statuses
	clock    ports.Clock
	pull     *sharepull.PullShare
}

// NewAcceptInvitation returns the use case over the dependencies.
func NewAcceptInvitation(deps Deps) *AcceptInvitation {
	return &AcceptInvitation{
		invitations: newInvitations(deps.Pull), crypto: deps.Pull.Crypto, folders: deps.Folders, vaults: deps.Vaults, locker: deps.Locker,
		statuses: deps.Statuses, clock: deps.Clock, pull: sharepull.NewPullShare(deps.Pull),
	}
}

// Execute verifies the invitation, makes the folder, adds it to the vault list as a vault only this plugin writes,
// writes the link with the pinned root of the owner and runs the first pass. A share received already is refused,
// and so is an invitation for the same share with another owner root. A share the owner ended, to which the owner
// added this reader again, is received into the vault it had: the reader keeps its files and the keys of the epochs
// it held, and reads the log again from its first entry.
func (u *AcceptInvitation) Execute(ctx context.Context, text string) (AcceptedShare, error) {
	o, err := u.open(ctx, text)
	if err != nil {
		return AcceptedShare{}, err
	}
	vaultID, link, isReceived, err := u.findReceivedLink(ctx, o.invitation.ShareRootID)
	if err != nil {
		return AcceptedShare{}, err
	}
	if err := checkReceivedLink(link, isReceived, o); err != nil {
		return AcceptedShare{}, err
	}
	read, err := u.follow(ctx, o)
	if err != nil {
		return AcceptedShare{}, err
	}
	if isReceived {
		return u.joinAgain(ctx, vaultID, o, read)
	}
	return u.receive(ctx, o, read)
}

func checkReceivedLink(link vaultlink.Link, isReceived bool, o openedInvitation) error {
	if !isReceived {
		return nil
	}
	if !bytes.Equal(link.Received.OwnerRoot, o.ownerChain.Root().Sign) {
		return domainshare.ErrOwnerChanged
	}
	if !link.Received.IsEnded {
		return domainshare.ErrAlreadyReceived
	}
	return nil
}

func (u *AcceptInvitation) receive(ctx context.Context, o openedInvitation, read followedLog) (AcceptedShare, error) {
	folder, err := u.folders.MakeReceivedFolder(ctx, domainshare.CleanName(read.position.Name))
	if err != nil {
		return AcceptedShare{}, err
	}
	vault, err := u.vaults.AddManagedVault(ctx, folder.Path, folder.Name, domainshare.PluginID)
	if err != nil {
		return AcceptedShare{}, err
	}
	unlock, err := u.locker.LockVault(ctx, vault.ID)
	if err != nil {
		return AcceptedShare{}, u.dropVault(ctx, vault.ID, err)
	}
	defer unlock()
	if err := u.writeLink(ctx, vault.ID, o, read); err != nil {
		return AcceptedShare{}, u.dropVault(ctx, vault.ID, err)
	}
	if err := u.runFirstPass(ctx, vault.ID); err != nil {
		return AcceptedShare{}, err
	}
	return AcceptedShare{VaultID: vault.ID, Name: vault.Name}, nil
}

func (u *AcceptInvitation) dropVault(ctx context.Context, id domain.VaultID, cause error) error {
	if _, err := u.vaults.RemoveVault(context.WithoutCancel(ctx), id); err != nil {
		return errors.Join(cause, fmt.Errorf("remove the vault of the share: %w", err))
	}
	return cause
}

func (u *AcceptInvitation) joinAgain(ctx context.Context, id domain.VaultID, o openedInvitation, read followedLog) (AcceptedShare, error) {
	unlock, err := u.locker.LockVault(ctx, id)
	if err != nil {
		return AcceptedShare{}, err
	}
	defer unlock()
	err = u.links.UpdateLink(ctx, id, func(fresh *vaultlink.Link) error {
		var seen map[string]vaultlink.SeenRevision
		if fresh.Received != nil {
			seen = fresh.Received.Seen
		}
		received, err := u.buildReceivedRecord(ctx, o, read, seen)
		if err != nil {
			return err
		}
		fresh.Received, fresh.CatalogName, fresh.ServerSeq = &received, read.position.Name, 0
		return nil
	})
	if err != nil {
		return AcceptedShare{}, err
	}
	if err := u.runFirstPass(ctx, id); err != nil {
		return AcceptedShare{}, err
	}
	return AcceptedShare{VaultID: id, Name: domainshare.CleanName(read.position.Name)}, nil
}

func (u *AcceptInvitation) runFirstPass(ctx context.Context, id domain.VaultID) error {
	result, err := u.pull.Execute(ctx, id)
	if err != nil {
		return err
	}
	return u.statuses.WriteStatus(ctx, id, getStatus(result, u.clock.Now()))
}

func (u *AcceptInvitation) buildReceivedRecord(ctx context.Context, o openedInvitation, read followedLog, seen map[string]vaultlink.SeenRevision) (vaultlink.ShareRecord, error) {
	keys, err := read.position.Keys.Encode()
	if err != nil {
		return vaultlink.ShareRecord{}, err
	}
	sealed, err := u.crypto.SealData(ctx, vaultlink.GetStateKeyContext(o.invitation.ShareRootID), keys)
	if err != nil {
		return vaultlink.ShareRecord{}, fmt.Errorf("seal the keys of the share: %w", err)
	}
	return vaultlink.ShareRecord{
		ShareRootID: hex.EncodeToString(o.invitation.ShareRootID), OwnerRoot: o.ownerChain.Root().Sign, OwnerChain: read.ownerChain,
		SealedKeys: sealed, ServerVersion: read.position.Version, HeadID: read.position.HeadID[:], VaultID: read.position.VaultID,
		Epoch: read.position.Epoch, KeyCommitment: read.position.Commitment, Name: read.position.Name, IsEnded: false, Seen: seen,
	}, nil
}

func (u *AcceptInvitation) writeLink(ctx context.Context, id domain.VaultID, o openedInvitation, read followedLog) error {
	received, err := u.buildReceivedRecord(ctx, o, read, nil)
	if err != nil {
		return err
	}
	link := vaultlink.Link{
		Server: "", RemoteVaultID: "", SealedKey: nil, LaterKeys: nil, CatalogName: read.position.Name, ServerSeq: 0, HighSeq: 0, FeedCursor: vaultlink.FeedCursor{FeedID: "", Seq: 0},
		RestoreEpochID: nil, Recovery: nil, Removed: nil, Retired: nil,
		Kind: vaultlink.KindReceived, Received: &received, UploadFailures: nil,
	}
	return u.links.WriteLink(ctx, id, link)
}
