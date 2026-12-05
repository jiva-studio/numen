// Package sharelog appends the entries of the log of a share the account owns.
package sharelog

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	domainshare "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

const (
	maxTries = 3
	keySize  = 32
)

var errMoved = errors.New("another device appended to the share log first")

// RootReader reads the share of a folder from its log.
type RootReader interface {
	GetRoot(ctx context.Context, id domain.VaultID, folder string, missing error) (domainshare.Root, error)
}

// Rotator prepares the entry that rotates the key of a share.
type Rotator interface {
	Prepare(ctx context.Context, root domainshare.Root, subject []byte) (domainshare.LogDraft, error)
}

// Deps are what appending to the log of a share needs.
type Deps struct {
	Reader   RootReader
	Rotation Rotator
	Shares   ports.ShareOwner
	Format   domainshare.LogFormat
	Crypto   ports.Crypto
	Entries  ports.ShareEntries
	Identity ports.Identity
	Links    ports.Links
	Clock    ports.Clock
	Random   io.Reader
}

// Writer signs the entries of the log of a share and appends them.
type Writer struct{ deps Deps }

// NewWriter returns the writer over the dependencies.
func NewWriter(deps Deps) *Writer { return &Writer{deps: deps} }

// Change appends the entry build makes from the share of the folder as its log reads now. It reads the log again and
// builds the entry again when another device appended first, up to three times (ErrLogBusy after). A share that is due a
// rotation gets one first, unless the entry is a rotation, a removal or a close itself.
func (w *Writer) Change(ctx context.Context, at domainshare.FolderRef, build func(root domainshare.Root) (domainshare.LogDraft, error)) (domainshare.Root, error) {
	hasRotated := false
	for range maxTries {
		tried, err := w.changeOnce(ctx, at, build, !hasRotated)
		if err != nil {
			return domainshare.Root{}, err
		}
		if tried.isDone {
			return tried.root, nil
		}
		hasRotated = hasRotated || tried.isRotated
	}
	return domainshare.Root{}, domainshare.ErrLogBusy
}

// attempt is one try of Change: isRotated says it appended a rotation before the entry, isDone that it appended the entry.
type attempt struct {
	root      domainshare.Root
	isDone    bool
	isRotated bool
}

func (w *Writer) changeOnce(ctx context.Context, at domainshare.FolderRef, build func(root domainshare.Root) (domainshare.LogDraft, error), mayRotate bool) (attempt, error) {
	root, err := w.deps.Reader.GetRoot(ctx, at.Vault, at.Folder, at.Missing)
	if err != nil {
		return attempt{}, err
	}
	d, err := build(root)
	if err != nil {
		return attempt{}, err
	}
	// A change rotates first at most once: a rotation sealed to an old box leaves the share marked, and the entry waits for no second one.
	isRotatingFirst := mayRotate && root.IsRotationDue() && !isRekeyOrClose(d.Kind)
	if isRotatingFirst {
		if d, err = w.deps.Rotation.Prepare(ctx, root, nil); err != nil {
			return attempt{}, err
		}
	}
	err = w.commit(ctx, at.Vault, root, d)
	if errors.Is(err, errMoved) {
		return attempt{root: root, isDone: false, isRotated: false}, nil
	}
	return attempt{root: root, isDone: err == nil && !isRotatingFirst, isRotated: err == nil && isRotatingFirst}, err
}

func isRekeyOrClose(kind domainshare.LogKind) bool {
	return kind == domainshare.LogRotate || kind == domainshare.LogRemoveReader || kind == domainshare.LogClose
}

func (w *Writer) commit(ctx context.Context, vault domain.VaultID, root domainshare.Root, d domainshare.LogDraft) error {
	entry, err := w.Sign(ctx, vault, root.ID, root.Version+1, root.HeadID, d)
	if err != nil {
		return err
	}
	return w.Append(ctx, entry, d.Seals, d.ReaderRevokes)
}

// Sign makes the entry of the draft at the version of the log of the share, after the entry with the id prev, and
// signs it as this device.
func (w *Writer) Sign(ctx context.Context, vault domain.VaultID, id []byte, version uint64, prev [32]byte, d domainshare.LogDraft) (*domainshare.LogEntry, error) {
	author, err := w.deps.Identity.GetPublicIdentity(ctx)
	if err != nil {
		return nil, err
	}
	if len(d.Body.Key) > 0 {
		// Read before the body is sealed: the epoch of the keys that seal it is this one or a later one, never an earlier one.
		d.Body.AccountEpoch = author.KeyEpoch
	}
	d.Body.At = w.deps.Clock.Now().UTC()
	owner, err := w.deps.Entries.EncodeOwnerBody(d.Body)
	if err != nil {
		return nil, err
	}
	sealedOwner, err := w.deps.Crypto.SealData(ctx, domainshare.GetOwnerBodyContext(id, version), owner)
	if err != nil {
		return nil, fmt.Errorf("seal the owner body: %w", err)
	}
	name, err := w.getShareName(ctx, vault, d.Folder)
	if err != nil {
		return nil, err
	}
	sealedShare, err := w.deps.Entries.SealBody(w.deps.Random, d.Key, id, d.Epoch, name)
	if err != nil {
		return nil, err
	}
	entry := &domainshare.LogEntry{
		ShareRootID: id, Version: version, Kind: d.Kind, VaultID: d.VaultID, Epoch: d.Epoch, SubjectKey: d.Subject,
		OwnerBody: sealedOwner, ShareBody: sealedShare, PrevKeySeal: d.Previous, KeyCommitment: nil, AuthorKey: author.DeviceSignKey,
		PrevHash: nil, Signature: nil,
	}
	if d.Kind == domainshare.LogCreate || d.Kind == domainshare.LogRemoveReader || d.Kind == domainshare.LogRotate {
		commitment := domainshare.GetKeyCommitment(d.Key, id, d.Epoch)
		entry.KeyCommitment = commitment[:]
	}
	if version > 1 {
		entry.PrevHash = prev[:]
	}
	if entry.Signature, err = w.deps.Identity.SignAsDevice(ctx, w.deps.Format.GetEntryMessage(entry)); err != nil {
		return nil, err
	}
	return entry, nil
}

// Append appends the signed entry with the seals beside it. An entry another device appended first at its version is
// an error the caller cannot answer but by reading the log again.
func (w *Writer) Append(ctx context.Context, entry *domainshare.LogEntry, seals []*domainshare.MemberSeal, readerRevokes uint64) error {
	isCommitted, err := w.deps.Shares.AppendLogEntry(ctx, entry, seals, readerRevokes)
	if errors.Is(err, domainshare.ErrReaderNotAdded) {
		return domainshare.ErrReaderNotAdded
	}
	if err != nil {
		return err
	}
	if !isCommitted {
		return errMoved
	}
	return nil
}

func (w *Writer) getShareName(ctx context.Context, id domain.VaultID, folder string) (domainshare.Body, error) {
	if domainshare.NormalizeFolder(folder) != "" {
		return domainshare.Body{Name: domainshare.GetShareName(folder)}, nil
	}
	link, err := w.deps.Links.ReadLink(ctx, id)
	if err != nil {
		return domainshare.Body{}, err
	}
	return domainshare.Body{Name: link.CatalogName}, nil
}
