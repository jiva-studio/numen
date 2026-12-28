package sharelog

import (
	"bytes"
	"context"
	"encoding/hex"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	domainshare "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

const (
	oldBoxesKey  = "share-reader-keys"
	oldBoxesText = "health.readerKeysUnchecked"
)

// Describe logs why the keys of the readers were not checked and returns the key of the sentence about it with its params.
type Describe func(ctx context.Context, err error) (detail string, params map[string]string)

// Rotation makes the entry that starts the next epoch of a share.
type Rotation struct {
	random   io.Reader
	seals    ports.ShareEntries
	chains   ports.ReaderChains
	health   ports.Health
	describe Describe
}

// NewRotation returns the rotation over the dependencies.
func NewRotation(random io.Reader, seals ports.ShareEntries, chains ports.ReaderChains, health ports.Health, describe Describe) *Rotation {
	return &Rotation{random: random, seals: seals, chains: chains, health: health, describe: describe}
}

// Prepare returns the draft of the next epoch of the share: a new key, sealed to the current account box key of each
// active reader but the subject, read from the chain the server stores. With a subject the draft removes that reader. A
// reader whose chain cannot be read or does not hold the box of the log gets the box of the log, so the draft never
// waits on the server; a health warning says so until a rotation checks every chain.
func (r *Rotation) Prepare(ctx context.Context, root domainshare.Root, subject []byte) (domainshare.LogDraft, error) {
	current, isKnown := root.GetKey()
	if !isKnown {
		return domainshare.LogDraft{}, domainshare.ErrNoKey
	}
	next := root.Epoch + 1
	raw, err := note.NewID(r.random, keySize)
	if err != nil {
		return domainshare.LogDraft{}, err
	}
	fresh := [32]byte(raw)
	previous, err := r.seals.SealPreviousKey(r.random, fresh, current, root.ID, next)
	if err != nil {
		return domainshare.LogDraft{}, err
	}
	targets, err := r.refreshBoxes(ctx, root.ID, selectSealTargets(root.Readers, subject))
	if err != nil {
		return domainshare.LogDraft{}, err
	}
	var seals []*domainshare.MemberSeal
	for _, reader := range targets.readers {
		seal, err := r.sealTo(reader, root.ID, next, fresh)
		if err != nil {
			return domainshare.LogDraft{}, err
		}
		seals = append(seals, seal)
	}
	kind := domainshare.LogRotate
	if len(subject) > 0 {
		kind = domainshare.LogRemoveReader
	}
	return domainshare.LogDraft{
		Kind: kind, Subject: subject, VaultID: nil, Epoch: next, Key: fresh, Folder: root.Folder,
		Body: domainshare.OwnerBody{Folder: "", Key: fresh[:], Reader: nil, AccountEpoch: 0, At: time.Time{}}, Seals: seals, Previous: previous,
		ReaderRevokes: targets.readerRevokes, HasCurrentBoxes: targets.isCurrent,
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

func (r *Rotation) refreshBoxes(ctx context.Context, shareID []byte, readers []domainshare.Reader) (sealTargets, error) {
	if len(readers) == 0 {
		return sealTargets{readers: readers, readerRevokes: 0, isCurrent: true}, nil
	}
	roots := make([][]byte, len(readers))
	for i, reader := range readers {
		roots[i] = reader.Root
	}
	chains, err := r.chains.GetReaderChains(ctx, shareID, roots)
	if err != nil {
		return sealTargets{readers: readers, readerRevokes: 0, isCurrent: false}, r.reportOldBoxes(ctx, err)
	}
	refreshed, failure := applyCurrentBoxes(readers, chains.Chains)
	if failure != nil {
		return sealTargets{readers: refreshed, readerRevokes: 0, isCurrent: false}, r.reportOldBoxes(ctx, failure)
	}
	return sealTargets{readers: refreshed, readerRevokes: chains.ReaderRevokes, isCurrent: true}, r.health.Clear(ctx, oldBoxesKey)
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

func (r *Rotation) reportOldBoxes(ctx context.Context, cause error) error {
	detail, params := r.describe(ctx, cause)
	return r.health.Report(ctx, health.Item{Key: oldBoxesKey, Severity: health.Warning, Text: oldBoxesText, Detail: detail, Params: params, Action: nil})
}

func (r *Rotation) sealTo(reader domainshare.Reader, shareID []byte, epoch uint32, key [32]byte) (*domainshare.MemberSeal, error) {
	if len(reader.Box) != keySize {
		return nil, fmt.Errorf("the reader %s has no account box key", reader.Fingerprint)
	}
	sealed, err := domainshare.SealToReader(r.random, [32]byte(reader.Box), shareID, reader.Root, epoch, key)
	if err != nil {
		return nil, err
	}
	return &domainshare.MemberSeal{ReaderKey: reader.Root, Sealed: sealed}, nil
}
