package share

import (
	"context"
	"errors"
	"io"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	domainshare "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

// CreateShare makes the share root of a folder and rewraps the files under it.
type CreateShare struct {
	read   Reader
	writer LogWriter
	format domainshare.LogFormat
	states ports.ShareStates
	locker ports.VaultLocker
	random io.Reader
	rewrap *RewrapFolder
}

// NewCreateShare returns the use case over the dependencies.
func NewCreateShare(deps Deps) *CreateShare {
	return &CreateShare{
		read: deps.Reader, writer: deps.Writer, format: deps.Format, states: deps.States, locker: deps.Locker, random: deps.Random,
		rewrap: NewRewrapFolder(deps),
	}
}

// Execute shares the folder of the vault with no reader yet; an empty folder is the whole vault. It refuses a folder
// inside a share or holding one, a vault that is received and a vault that is not synced. It returns after the files are
// rewrapped; a rewrap that ends early is resumed by the next pass over the vault. It holds the vault while it works, so
// a pass that is sending files of the folder ends before the rewrap reads them, and the next pass sends them into the
// share.
func (u *CreateShare) Execute(ctx context.Context, id domain.VaultID, folder string) error {
	unlock, err := u.locker.LockVault(ctx, id)
	if err != nil {
		return err
	}
	defer unlock()
	normalized := domainshare.NormalizeFolder(folder)
	remote, err := u.read.GetRemote(ctx, id)
	if err != nil {
		return err
	}
	roots, err := u.read.Execute(ctx, id)
	if err != nil {
		return err
	}
	if err := domainshare.CheckNesting(normalized, domainshare.ListFolders(roots)); err != nil {
		return err
	}
	root, err := u.create(ctx, id, remote, normalized)
	if err != nil {
		return err
	}
	return u.rewrap.Execute(ctx, id, root)
}

func (u *CreateShare) create(ctx context.Context, id domain.VaultID, remote []byte, folder string) (domainshare.Root, error) {
	shareID, err := note.NewID(u.random, idSize)
	if err != nil {
		return domainshare.Root{}, err
	}
	key, err := note.NewID(u.random, keySize)
	if err != nil {
		return domainshare.Root{}, err
	}
	keys := domainshare.Keys{}.Add(0, [32]byte(key))
	body := domainshare.OwnerBody{Folder: folder, Key: key, Reader: nil, AccountEpoch: 0, At: time.Time{}}
	entry, err := u.writer.Sign(ctx, id, shareID, 1, [32]byte{}, domainshare.LogDraft{
		Kind: domainshare.LogCreate, Subject: nil, VaultID: remote, Epoch: 0, Key: [32]byte(key), Folder: folder, Body: body, Seals: nil, Previous: nil,
		ReaderRevokes: 0, HasCurrentBoxes: true,
	})
	if err != nil {
		return domainshare.Root{}, err
	}
	if err := setPhase(ctx, u.states, id, shareID, domainshare.PhaseCreated); err != nil {
		return domainshare.Root{}, err
	}
	if err := u.writer.Append(ctx, entry, nil, 0); err != nil {
		return domainshare.Root{}, errors.Join(err, dropPhase(ctx, u.states, id, shareID))
	}
	return domainshare.Root{
		ID: shareID, VaultID: remote, Folder: folder, Epoch: 0, Keys: keys, Readers: nil, Version: 1,
		HeadID: u.format.GetEntryID(entry), IsClosed: false, Phase: domainshare.PhaseCreated, Rotation: domainshare.RotationMark{Epoch: 0, IsSet: false},
		Account: domainshare.AccountEpochs{Key: 0, Device: 0},
	}, nil
}

// RewrapFolder rewraps the files of a share that is not rewrapped yet.
type RewrapFolder struct {
	rewrap Rewrap
	states ports.ShareStates
}

// NewRewrapFolder returns the use case over the dependencies.
func NewRewrapFolder(deps Deps) *RewrapFolder {
	return &RewrapFolder{rewrap: deps.Rewrap, states: deps.States}
}

// Execute commits a share revision for each live file under the folder of the root that is not one yet, with the
// blob of its head, so a pass that stopped halfway continues where it stopped. The share is rewrapped after.
func (u *RewrapFolder) Execute(ctx context.Context, id domain.VaultID, root domainshare.Root) error {
	if err := u.rewrap.Execute(ctx, id, root); err != nil {
		return err
	}
	return setPhase(ctx, u.states, id, root.ID, domainshare.PhaseRewrapped)
}
