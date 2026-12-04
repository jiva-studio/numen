package share

import (
	"bytes"
	"context"
	"io"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/shared/identity"
	domainshare "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// AddReaderInput is the folder, the code of the person and the label the owner gives it. IsConfirmed says the owner
// accepts a label that another person had before.
type AddReaderInput struct {
	VaultID     domain.VaultID
	Folder      string
	Code        string
	Label       string
	IsConfirmed bool
}

// ReaderInvitation is what the owner sends a reader: the text of the invitation and the account fingerprint of the reader.
type ReaderInvitation struct {
	Text        string
	Fingerprint string
}

type AddReader struct {
	identity ports.Identity
	writer   LogWriter
	states   ports.ShareStates
	random   io.Reader
}

// NewAddReader returns the use case over the dependencies.
func NewAddReader(deps Deps) *AddReader {
	return &AddReader{identity: deps.Identity, writer: deps.Writer, states: deps.States, random: deps.Random}
}

// Execute seals the key of the share to the account of the reader and appends the entry that makes it a reader. It
// waits for a share whose files are not all rewrapped (ErrNotReady), and refuses the owner itself, a reader the
// folder has and a label of another person that is not confirmed, a label over 200 bytes and a folder with the most readers.
func (u *AddReader) Execute(ctx context.Context, in AddReaderInput) (ReaderInvitation, error) {
	chain, err := domainshare.ParseReaderCode(in.Code)
	if err != nil {
		return ReaderInvitation{}, err
	}
	own, err := u.identity.GetPublicIdentity(ctx)
	if err != nil {
		return ReaderInvitation{}, err
	}
	ownChain, err := identity.ParseChain(own.Chain)
	if err != nil {
		return ReaderInvitation{}, err
	}
	if bytes.Equal(ownChain.Root().Sign, chain.Root().Sign) {
		return ReaderInvitation{}, domainshare.ErrOwnIdentity
	}
	at := domainshare.FolderRef{Vault: in.VaultID, Folder: in.Folder, Missing: domainshare.ErrNotReady}
	root, err := u.writer.Change(ctx, at, func(root domainshare.Root) (domainshare.LogDraft, error) { return u.prepareAdd(root, chain, in) })
	if err != nil {
		return ReaderInvitation{}, err
	}
	if err := setPhase(ctx, u.states, in.VaultID, root.ID, domainshare.PhaseActive); err != nil {
		return ReaderInvitation{}, err
	}
	fingerprint := chain.Root().Fingerprint()
	text := domainshare.NewInvitation(domainshare.Invitation{ShareRootID: root.ID, ReaderFingerprint: fingerprint, OwnerChain: own.Chain})
	return ReaderInvitation{Text: text, Fingerprint: fingerprint.String()}, nil
}

func (u *AddReader) prepareAdd(root domainshare.Root, chain identity.Chain, in AddReaderInput) (domainshare.LogDraft, error) {
	if root.Phase == domainshare.PhaseCreated {
		return domainshare.LogDraft{}, domainshare.ErrNotReady
	}
	readerRoot := chain.Root().Sign
	if err := domainshare.CheckReader(root.Readers, readerRoot, in.Label, in.IsConfirmed); err != nil {
		return domainshare.LogDraft{}, err
	}
	if root.CountActiveReaders() >= domainshare.MaxReaders {
		return domainshare.LogDraft{}, domainshare.ErrShareFull
	}
	key, isKnown := root.GetKey()
	if !isKnown {
		return domainshare.LogDraft{}, domainshare.ErrNoKey
	}
	box := chain.GetKeyHistory().AccountBoxKey()
	sealed, err := domainshare.SealToReader(u.random, box, root.ID, readerRoot, root.Epoch, key)
	if err != nil {
		return domainshare.LogDraft{}, err
	}
	reader := &domainshare.Reader{
		Root: readerRoot, Box: box[:], Label: in.Label, Fingerprint: chain.Root().Fingerprint().String(), AddedAt: time.Time{}, RemovedAt: time.Time{},
	}
	return domainshare.LogDraft{
		Kind: domainshare.LogAddReader, Subject: readerRoot, VaultID: nil, Epoch: root.Epoch, Key: key, Folder: root.Folder,
		Body:  domainshare.OwnerBody{Folder: "", Key: nil, Reader: reader, AccountEpoch: 0, At: time.Time{}},
		Seals: []*domainshare.MemberSeal{{ReaderKey: readerRoot, Sealed: sealed}}, Previous: nil,
		ReaderRevokes: 0, HasCurrentBoxes: true,
	}, nil
}

type RemoveReader struct {
	writer   LogWriter
	rotation Rotation
}

// NewRemoveReader returns the use case over the dependencies.
func NewRemoveReader(deps Deps) *RemoveReader {
	return &RemoveReader{writer: deps.Writer, rotation: deps.Rotation}
}

// Execute appends the entry that removes the reader with the account fingerprint and starts the next epoch: a new
// key, sealed to the current account box key of each reader that remains, read from the chain the server stores. A
// reader whose chain cannot be read or does not hold the box of the log gets the box of the log, so a removal never
// waits on the server; a health warning says so until a removal checks every chain.
func (u *RemoveReader) Execute(ctx context.Context, id domain.VaultID, folder, fingerprint string) error {
	at := domainshare.FolderRef{Vault: id, Folder: folder, Missing: domainshare.ErrNotShared}
	_, err := u.writer.Change(ctx, at, func(root domainshare.Root) (domainshare.LogDraft, error) {
		reader, isFound := root.FindReaderByFingerprint(fingerprint)
		if !isFound {
			return domainshare.LogDraft{}, domainshare.ErrUnknownReader
		}
		return u.rotation.Prepare(ctx, root, reader.Root)
	})
	return err
}

// StopShare stops sharing a folder.
type StopShare struct{ writer LogWriter }

// NewStopShare returns the use case over the dependencies.
func NewStopShare(deps Deps) *StopShare { return &StopShare{writer: deps.Writer} }

// Execute appends the entry that closes the share and removes every reader. The files keep their share metadata
// until they are written again; the keys stay in the log for the owner to read them.
func (u *StopShare) Execute(ctx context.Context, id domain.VaultID, folder string) error {
	at := domainshare.FolderRef{Vault: id, Folder: folder, Missing: domainshare.ErrNotShared}
	_, err := u.writer.Change(ctx, at, func(root domainshare.Root) (domainshare.LogDraft, error) {
		key, isKnown := root.GetKey()
		if !isKnown {
			return domainshare.LogDraft{}, domainshare.ErrNoKey
		}
		return domainshare.LogDraft{
			Kind: domainshare.LogClose, Subject: nil, VaultID: nil, Epoch: root.Epoch, Key: key, Folder: root.Folder,
			Body: domainshare.OwnerBody{Folder: "", Key: nil, Reader: nil, AccountEpoch: 0, At: time.Time{}}, Seals: nil, Previous: nil,
			ReaderRevokes: 0, HasCurrentBoxes: true,
		}, nil
	})
	return err
}

// ShareFolder shares a folder with a reader, making the share first when the folder has none.
type ShareFolder struct{ deps Deps }

// NewShareFolder returns the use case over the dependencies.
func NewShareFolder(deps Deps) *ShareFolder { return &ShareFolder{deps: deps} }

func (u *ShareFolder) Execute(ctx context.Context, in AddReaderInput) (ReaderInvitation, error) {
	overview, err := NewGetShare(u.deps).Execute(ctx, in.VaultID, in.Folder)
	if err != nil {
		return ReaderInvitation{}, err
	}
	if overview.State == domainshare.StateNotShared {
		if err := NewCreateShare(u.deps).Execute(ctx, in.VaultID, in.Folder); err != nil {
			return ReaderInvitation{}, err
		}
	}
	return NewAddReader(u.deps).Execute(ctx, in)
}
