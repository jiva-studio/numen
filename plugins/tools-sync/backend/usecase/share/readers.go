package share

import (
	"bytes"
	"context"
	"encoding/hex"
	"fmt"
	"slices"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	domainshare "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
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

type AddReader struct{ base }

// NewAddReader returns the use case over the dependencies.
func NewAddReader(deps Deps) *AddReader { return &AddReader{base: base{deps: deps}} }

// Execute seals the key of the share to the account of the reader and appends the entry that makes it a reader. It
// waits for a share whose files are not all rewrapped (ErrNotReady), and refuses the owner itself, a reader the
// folder has and a label of another person that is not confirmed, a label over 200 bytes and a folder with the most readers.
func (u *AddReader) Execute(ctx context.Context, in AddReaderInput) (ReaderInvitation, error) {
	chain, err := domainshare.ParseReaderCode(in.Code)
	if err != nil {
		return ReaderInvitation{}, err
	}
	own, err := u.deps.Identity.GetPublicIdentity(ctx)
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
	at := ref{vault: in.VaultID, folder: in.Folder, missing: domainshare.ErrNotReady}
	root, err := u.change(ctx, at, func(root domainshare.Root) (draft, error) { return u.prepareAdd(root, chain, in) })
	if err != nil {
		return ReaderInvitation{}, err
	}
	if err := u.setPhase(ctx, in.VaultID, root.ID, domainshare.PhaseActive); err != nil {
		return ReaderInvitation{}, err
	}
	fingerprint := chain.Root().Fingerprint()
	text := domainshare.NewInvitation(domainshare.Invitation{ShareRootID: root.ID, ReaderFingerprint: fingerprint, OwnerChain: own.Chain})
	return ReaderInvitation{Text: text, Fingerprint: fingerprint.String()}, nil
}

func (u *AddReader) prepareAdd(root domainshare.Root, chain identity.Chain, in AddReaderInput) (draft, error) {
	if root.Phase == domainshare.PhaseCreated {
		return draft{}, domainshare.ErrNotReady
	}
	readerRoot := chain.Root().Sign
	if err := domainshare.CheckReader(root.Readers, readerRoot, in.Label, in.IsConfirmed); err != nil {
		return draft{}, err
	}
	if root.CountActiveReaders() >= domainshare.MaxReaders {
		return draft{}, domainshare.ErrShareFull
	}
	key, isKnown := root.GetKey()
	if !isKnown {
		return draft{}, errNoKey
	}
	box := chain.AccountBoxKey()
	sealed, err := domainshare.SealToReader(u.deps.Random, box, root.ID, readerRoot, root.Epoch, key)
	if err != nil {
		return draft{}, err
	}
	reader := &domainshare.Reader{
		Root: readerRoot, Box: box[:], Label: in.Label, Fingerprint: chain.Root().Fingerprint().String(), AddedAt: time.Time{}, RemovedAt: time.Time{},
	}
	return draft{
		kind: domainshare.LogAddReader, subject: readerRoot, vaultID: nil, epoch: root.Epoch, key: key, folder: root.Folder,
		body:  domainshare.OwnerBody{Folder: "", Key: nil, Reader: reader, AccountEpoch: 0, At: time.Time{}},
		seals: []*domainshare.MemberSeal{{ReaderKey: readerRoot, Sealed: sealed}}, previous: nil,
		readerRevokes: 0, hasCurrentBoxes: true,
	}, nil
}

type RemoveReader struct{ base }

// NewRemoveReader returns the use case over the dependencies.
func NewRemoveReader(deps Deps) *RemoveReader { return &RemoveReader{base: base{deps: deps}} }

// Execute appends the entry that removes the reader with the account fingerprint and starts the next epoch: a new
// key, sealed to the current account box key of each reader that remains, read from the chain the server stores. A
// reader whose chain cannot be read or does not hold the box of the log gets the box of the log, so a removal never
// waits on the server; a health warning says so until a removal checks every chain.
func (u *RemoveReader) Execute(ctx context.Context, id domain.VaultID, folder, fingerprint string) error {
	at := ref{vault: id, folder: folder, missing: domainshare.ErrNotShared}
	_, err := u.change(ctx, at, func(root domainshare.Root) (draft, error) {
		reader, isFound := root.FindReaderByFingerprint(fingerprint)
		if !isFound {
			return draft{}, domainshare.ErrUnknownReader
		}
		return u.newRotation(ctx, root, reader.Root)
	})
	return err
}

func (b base) newRotation(ctx context.Context, root domainshare.Root, subject []byte) (draft, error) {
	current, isKnown := root.GetKey()
	if !isKnown {
		return draft{}, errNoKey
	}
	next := root.Epoch + 1
	raw, err := note.NewID(b.deps.Random, keySize)
	if err != nil {
		return draft{}, err
	}
	fresh := [32]byte(raw)
	previous, err := domainshare.SealPreviousKey(b.deps.Random, fresh, current, root.ID, next)
	if err != nil {
		return draft{}, err
	}
	targets, err := b.refreshBoxes(ctx, root.ID, selectSealTargets(root.Readers, subject))
	if err != nil {
		return draft{}, err
	}
	var seals []*domainshare.MemberSeal
	for _, reader := range targets.readers {
		seal, err := b.sealTo(reader, root.ID, next, fresh)
		if err != nil {
			return draft{}, err
		}
		seals = append(seals, seal)
	}
	kind := domainshare.LogRotate
	if len(subject) > 0 {
		kind = domainshare.LogRemoveReader
	}
	return draft{
		kind: kind, subject: subject, vaultID: nil, epoch: next, key: fresh, folder: root.Folder,
		body: domainshare.OwnerBody{Folder: "", Key: fresh[:], Reader: nil, AccountEpoch: 0, At: time.Time{}}, seals: seals, previous: previous,
		readerRevokes: targets.readerRevokes, hasCurrentBoxes: targets.isCurrent,
	}, nil
}

func selectSealTargets(readers []domainshare.Reader, subject []byte) []domainshare.Reader {
	var targets []domainshare.Reader
	for _, reader := range readers {
		if reader.IsActive() && !bytes.Equal(reader.Root, subject) {
			targets = append(targets, reader)
		}
	}
	return targets
}

// sealTargets are the readers a new key is sealed to. readerRevokes is the count of reader revokes the server read with their chains,
// and isCurrent false means a reader keeps the box of the log because its chain could not be read or checked: then readerRevokes is 0,
// so the server keeps the share marked for a rotation.
type sealTargets struct {
	readers       []domainshare.Reader
	readerRevokes uint64
	isCurrent     bool
}

func (b base) refreshBoxes(ctx context.Context, shareID []byte, readers []domainshare.Reader) (sealTargets, error) {
	if len(readers) == 0 {
		return sealTargets{readers: readers, readerRevokes: 0, isCurrent: true}, nil
	}
	roots := make([][]byte, len(readers))
	for i, reader := range readers {
		roots[i] = reader.Root
	}
	chains, err := b.deps.ReaderChains.GetReaderChains(ctx, shareID, roots)
	if err != nil {
		return sealTargets{readers: readers, readerRevokes: 0, isCurrent: false}, b.reportOldBoxes(ctx, err)
	}
	refreshed, failure := applyCurrentBoxes(readers, chains.Chains)
	if failure != nil {
		return sealTargets{readers: refreshed, readerRevokes: 0, isCurrent: false}, b.reportOldBoxes(ctx, failure)
	}
	return sealTargets{readers: refreshed, readerRevokes: chains.ReaderRevokes, isCurrent: true}, b.deps.Health.Clear(ctx, oldBoxesKey)
}

func applyCurrentBoxes(readers []domainshare.Reader, chains map[string][]byte) ([]domainshare.Reader, error) {
	refreshed := slices.Clone(readers)
	var failures []error
	for i, reader := range readers {
		chain, isServed := chains[hex.EncodeToString(reader.Root)]
		if !isServed {
			continue
		}
		box, err := reader.GetCurrentBox(chain)
		if err != nil {
			failures = append(failures, fmt.Errorf("reader %s: %w", reader.Fingerprint, err))
			continue
		}
		refreshed[i].Box = box[:]
	}
	if len(failures) > 0 {
		return refreshed, fmt.Errorf("%d of %d readers, first %w", len(failures), len(readers), failures[0])
	}
	return refreshed, nil
}

const (
	oldBoxesKey  = "share-reader-keys"
	oldBoxesText = "Could not check the current keys of the readers of a shared folder"
)

func (b base) reportOldBoxes(ctx context.Context, cause error) error {
	return b.deps.Health.Report(ctx, health.Item{Key: oldBoxesKey, Severity: health.Warning, Text: oldBoxesText, Detail: cause.Error(), Action: nil})
}

func (b base) sealTo(reader domainshare.Reader, shareID []byte, epoch uint32, key [32]byte) (*domainshare.MemberSeal, error) {
	if len(reader.Box) != keySize {
		return nil, fmt.Errorf("the reader %s has no account box key", reader.Fingerprint)
	}
	sealed, err := domainshare.SealToReader(b.deps.Random, [32]byte(reader.Box), shareID, reader.Root, epoch, key)
	if err != nil {
		return nil, err
	}
	return &domainshare.MemberSeal{ReaderKey: reader.Root, Sealed: sealed}, nil
}

// StopShare stops sharing a folder.
type StopShare struct{ base }

// NewStopShare returns the use case over the dependencies.
func NewStopShare(deps Deps) *StopShare { return &StopShare{base: base{deps: deps}} }

// Execute appends the entry that closes the share and removes every reader. The files keep their share metadata
// until they are written again; the keys stay in the log for the owner to read them.
func (u *StopShare) Execute(ctx context.Context, id domain.VaultID, folder string) error {
	at := ref{vault: id, folder: folder, missing: domainshare.ErrNotShared}
	_, err := u.change(ctx, at, func(root domainshare.Root) (draft, error) {
		key, isKnown := root.GetKey()
		if !isKnown {
			return draft{}, errNoKey
		}
		return draft{
			kind: domainshare.LogClose, subject: nil, vaultID: nil, epoch: root.Epoch, key: key, folder: root.Folder,
			body: domainshare.OwnerBody{Folder: "", Key: nil, Reader: nil, AccountEpoch: 0, At: time.Time{}}, seals: nil, previous: nil,
			readerRevokes: 0, hasCurrentBoxes: true,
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
