package receive

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	domainshare "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// Preview is what a reader sees of an invitation before it accepts.
type Preview struct {
	ShareName        string
	OwnerFingerprint string
	IsForThisAccount bool
	IsReceived       bool
}

// ReadInvitation shows what an invitation offers.
type ReadInvitation struct{ base }

// NewReadInvitation returns the use case over the dependencies.
func NewReadInvitation(deps Deps) *ReadInvitation { return &ReadInvitation{base: base{deps: deps}} }

// Execute verifies the invitation and the share log it names, and stores nothing. An invitation for another account
// is ErrNotForThisAccount.
func (u *ReadInvitation) Execute(ctx context.Context, text string) (Preview, error) {
	o, err := u.deps.Invitations.Open(ctx, text)
	if err != nil {
		return Preview{}, err
	}
	if o.IsReceived && !bytes.Equal(o.Link.Received.OwnerRoot, o.OwnerChain.Root().Sign) {
		return Preview{}, domainshare.ErrOwnerChanged
	}
	read, err := u.deps.Invitations.Follow(ctx, o)
	if err != nil && !(o.IsReceived && errors.Is(err, domainshare.ErrEnded)) {
		return Preview{}, err
	}
	name := read.Position.Name
	if name == "" && o.IsReceived {
		name = o.Link.Received.Name
	}
	return Preview{
		ShareName: domainshare.CleanName(name), OwnerFingerprint: o.OwnerChain.Root().Fingerprint().String(),
		IsForThisAccount: true, IsReceived: o.IsReceived && !o.Link.Received.IsEnded,
	}, nil
}

type AcceptedShare struct {
	VaultID domain.VaultID
	Name    string
}

// AcceptInvitation receives the folder of an invitation as a vault of this computer.
type AcceptInvitation struct{ base }

// NewAcceptInvitation returns the use case over the dependencies.
func NewAcceptInvitation(deps Deps) *AcceptInvitation {
	return &AcceptInvitation{base: base{deps: deps}}
}

// Execute verifies the invitation, makes the folder, adds it to the vault list as a vault only this plugin writes,
// writes the link with the pinned root of the owner and runs the first pass. A share received already is refused,
// and so is an invitation for the same share with another owner root. A share the owner ended, to which the owner
// added this reader again, is received into the vault it had: the reader keeps its files and the keys of the epochs
// it held, and reads the log again from its first entry.
func (u *AcceptInvitation) Execute(ctx context.Context, text string) (AcceptedShare, error) {
	o, err := u.deps.Invitations.Open(ctx, text)
	if err != nil {
		return AcceptedShare{}, err
	}
	if err := checkReceivedLink(o); err != nil {
		return AcceptedShare{}, err
	}
	read, err := u.deps.Invitations.Follow(ctx, o)
	if err != nil {
		return AcceptedShare{}, err
	}
	if o.IsReceived {
		return u.joinAgain(ctx, o, read)
	}
	return u.receive(ctx, o, read)
}

func checkReceivedLink(o ports.OpenedInvitation) error {
	if !o.IsReceived {
		return nil
	}
	if !bytes.Equal(o.Link.Received.OwnerRoot, o.OwnerChain.Root().Sign) {
		return domainshare.ErrOwnerChanged
	}
	if !o.Link.Received.IsEnded {
		return domainshare.ErrAlreadyReceived
	}
	return nil
}

func (u *AcceptInvitation) receive(ctx context.Context, o ports.OpenedInvitation, read ports.FollowedLog) (AcceptedShare, error) {
	folder, err := u.deps.Folders.MakeReceivedFolder(ctx, domainshare.CleanName(read.Position.Name))
	if err != nil {
		return AcceptedShare{}, err
	}
	vault, err := u.deps.Vaults.AddManagedVault(ctx, folder.Path, folder.Name, domainshare.PluginID)
	if err != nil {
		return AcceptedShare{}, err
	}
	unlock, err := u.deps.Locker.LockVault(ctx, vault.ID)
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
	if _, err := u.deps.Vaults.RemoveVault(context.WithoutCancel(ctx), id); err != nil {
		return errors.Join(cause, fmt.Errorf("remove the vault of the share: %w", err))
	}
	return cause
}

func (u *AcceptInvitation) joinAgain(ctx context.Context, o ports.OpenedInvitation, read ports.FollowedLog) (AcceptedShare, error) {
	id := o.VaultID
	unlock, err := u.deps.Locker.LockVault(ctx, id)
	if err != nil {
		return AcceptedShare{}, err
	}
	defer unlock()
	err = u.deps.Links.UpdateLink(ctx, id, func(fresh *vaultlink.Link) error {
		var seen map[string]vaultlink.SeenRevision
		if fresh.Received != nil {
			seen = fresh.Received.Seen
		}
		received, err := u.buildReceivedRecord(ctx, o, read, seen)
		if err != nil {
			return err
		}
		fresh.Received, fresh.CatalogName, fresh.ServerSeq = &received, read.Position.Name, 0
		return nil
	})
	if err != nil {
		return AcceptedShare{}, err
	}
	if err := u.runFirstPass(ctx, id); err != nil {
		return AcceptedShare{}, err
	}
	return AcceptedShare{VaultID: id, Name: domainshare.CleanName(read.Position.Name)}, nil
}

func (u *AcceptInvitation) runFirstPass(ctx context.Context, id domain.VaultID) error {
	result, err := u.deps.Pull.Execute(ctx, id)
	if err != nil {
		return err
	}
	return u.deps.Statuses.WriteStatus(ctx, id, getStatus(result, u.deps.Clock.Now()))
}

func (u *AcceptInvitation) buildReceivedRecord(
	ctx context.Context, o ports.OpenedInvitation, read ports.FollowedLog, seen map[string]vaultlink.SeenRevision,
) (vaultlink.ShareRecord, error) {
	keys, err := u.deps.Codec.EncodeKeys(read.Position.Keys)
	if err != nil {
		return vaultlink.ShareRecord{}, err
	}
	sealed, err := u.deps.Crypto.SealData(ctx, vaultlink.GetStateKeyContext(o.Invitation.ShareRootID), keys)
	if err != nil {
		return vaultlink.ShareRecord{}, fmt.Errorf("seal the keys of the share: %w", err)
	}
	position := read.Position
	return vaultlink.ShareRecord{
		ShareRootID: hex.EncodeToString(o.Invitation.ShareRootID), OwnerRoot: o.OwnerChain.Root().Sign, OwnerChain: read.OwnerChain,
		SealedKeys: sealed, ServerVersion: position.Version, HeadID: position.HeadID[:], VaultID: position.VaultID,
		Epoch: position.Epoch, KeyCommitment: position.Commitment, Name: position.Name, IsEnded: false, Seen: seen,
	}, nil
}

func (u *AcceptInvitation) writeLink(ctx context.Context, id domain.VaultID, o ports.OpenedInvitation, read ports.FollowedLog) error {
	received, err := u.buildReceivedRecord(ctx, o, read, nil)
	if err != nil {
		return err
	}
	link := vaultlink.Link{
		Server: "", RemoteVaultID: "", SealedKey: nil, LaterKeys: nil, CatalogName: read.Position.Name, ServerSeq: 0, HighSeq: 0, FeedCursor: vaultlink.FeedCursor{FeedID: "", Seq: 0},
		RestoreEpochID: nil, Recovery: nil, Removed: nil, Retired: nil,
		Kind: vaultlink.KindReceived, Received: &received, UploadFailures: nil,
	}
	return u.deps.Links.WriteLink(ctx, id, link)
}
