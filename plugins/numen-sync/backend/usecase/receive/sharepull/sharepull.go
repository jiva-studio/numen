// Package sharepull brings the files of a received share into its vault: it follows the share log after the entry
// it verified last, then applies the changes of the share. It writes nothing to the server.
package sharepull

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/restore"
	domainshare "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/trust"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

var (
	errNotReceived = errors.New("the vault is not a received share")
	errBadHead     = errors.New("the head of the share log kept in the link is not an entry id")
)

// Applier applies the changes of one pull to the vault. A change the server may not serve now stops the pull with
// domainshare.RateLimitedError, and the pull goes on with the next pass. After a full listing of the share,
// RemoveAbsent removes the files whose ids the listing did not name.
type Applier interface {
	Apply(ctx context.Context, change *note.SharedRevision) error
	RemoveAbsent(ctx context.Context, present map[string]bool) error
}

// RunState is what one pull read of the share before it applies its changes: the vault, the share, the record of the
// share in the link, the authors and the keys the share log gives, and the records and the result of the pull.
type RunState struct {
	VaultID     domain.VaultID
	ShareRootID []byte
	Received    *vaultlink.ShareRecord
	Authors     trust.Authors
	Keys        domainshare.Keys
	Records     *transfer.Table
	Progress    *restore.Progress
}

// RunBuilder builds the applier of one pull over what the pull read.
type RunBuilder interface {
	Build(state RunState) Applier
}

// Deps are what pulling a received share needs.
type Deps struct {
	Shares         ports.ShareReader
	ShareFormat    domainshare.LogFormat
	RevisionFormat note.ShareRevisionFormat
	Crypto         ports.Crypto
	Box            ports.Box
	Codec          domainshare.LogCodec
	Identity       ports.Identity
	Links          ports.Links
	Records        ports.Records
	Runs           RunBuilder
}

// PullShare brings the files of a received share into its vault.
type PullShare struct{ deps Deps }

// NewPullShare returns the use case over the dependencies.
func NewPullShare(deps Deps) *PullShare { return &PullShare{deps: deps} }

// openedShare is the share of a received link with its keys opened, and the signing key of this reader.
type openedShare struct {
	rootID []byte
	reader []byte
	keys   domainshare.Keys
}

// Execute reads the share log after the entry it verified last, then the changes of the share, and applies them by
// the rule of three hashes: a file that differs from its base is left as it is and counted. It writes nothing to the
// server. A share the owner ended stops the pass with ErrEnded and keeps the files. A reset lists the share again from
// seq 0 and removes the files the listing does not name; a listing that fails or that the server stops keeps the
// cursor and removes no file it did not list, while the changes it listed are applied as in any pull.
func (u *PullShare) Execute(ctx context.Context, id domain.VaultID) (restore.PullResult, error) {
	link, err := u.deps.Links.ReadLink(ctx, id)
	if errors.Is(err, vaultlink.ErrNotConnected) {
		return restore.PullResult{}, errNotReceived
	}
	if err != nil {
		return restore.PullResult{}, err
	}
	if !link.IsReceived() {
		return restore.PullResult{}, errNotReceived
	}
	if link.Received.IsEnded {
		return restore.PullResult{}, domainshare.ErrEnded
	}
	share, err := u.open(ctx, link)
	if err != nil {
		return restore.PullResult{}, err
	}
	records, err := u.deps.Records.ReadRecords(ctx, id)
	if err != nil {
		return restore.PullResult{}, err
	}
	progress := restore.NewProgress()
	err = u.pull(ctx, id, &link, share, pageState{records: transfer.NewTable(records), progress: progress})
	if ended, isEnded := errors.AsType[domainshare.EndedError](err); isEnded {
		err = u.end(ctx, id, &link, ended.Version)
	}
	return progress.GetResult(), err
}

func (u *PullShare) open(ctx context.Context, link vaultlink.Link) (openedShare, error) {
	shareID, err := hex.DecodeString(link.Received.ShareRootID)
	if err != nil {
		return openedShare{}, fmt.Errorf("read the share id of the link: %w", err)
	}
	plain, err := u.deps.Crypto.OpenData(ctx, vaultlink.GetStateKeyContext(shareID), link.Received.SealedKeys)
	if err != nil {
		return openedShare{}, fmt.Errorf("open the keys of the share: %w", err)
	}
	keys, err := u.deps.Codec.ParseKeys(plain)
	if err != nil {
		return openedShare{}, err
	}
	own, err := u.deps.Identity.GetPublicIdentity(ctx)
	if err != nil {
		return openedShare{}, err
	}
	chain, err := identity.ParseChain(own.Chain)
	if err != nil {
		return openedShare{}, err
	}
	return openedShare{rootID: shareID, reader: chain.Root().Sign, keys: keys}, nil
}

func (u *PullShare) followLog(ctx context.Context, id domain.VaultID, link *vaultlink.Link, share openedShare) (domainshare.Keys, trust.Authors, error) {
	received := link.Received
	headID, err := toEntryID(received.HeadID)
	if err != nil {
		return nil, trust.Authors{}, err
	}
	page, err := u.deps.Shares.GetLog(ctx, share.rootID, received.ServerVersion-1)
	if err != nil {
		return nil, trust.Authors{}, err
	}
	chain := page.OwnerChain
	entries, err := domainshare.ListEntriesAfter(page.Entries, received.ServerVersion, headID, u.deps.ShareFormat)
	if err != nil {
		return nil, trust.Authors{}, err
	}
	authors, err := trust.NewOwnerAuthors(received.OwnerChain, chain)
	if err != nil {
		return nil, trust.Authors{}, err
	}
	rules := domainshare.Rules{
		ShareRootID: share.rootID, Reader: share.reader, Authors: authors, Open: u.deps.Box.OpenBox, Codec: u.deps.Codec, Format: u.deps.ShareFormat,
		LogID: trust.GetShareLogID(share.rootID),
	}
	follower := domainshare.NewFollower(rules, domainshare.Position{
		VaultID: received.VaultID, Version: received.ServerVersion, HeadID: headID, Epoch: received.Epoch, Commitment: received.KeyCommitment,
		Keys: share.keys, Name: received.Name, IsActive: true, IsEnded: false,
	})
	if err := follower.Follow(ctx, entries, page.Seal); err != nil {
		return nil, trust.Authors{}, err
	}
	position := follower.GetPosition()
	if len(position.Keys) != len(share.keys) {
		if err := u.sealKeys(ctx, link, share.rootID, position.Keys); err != nil {
			return nil, trust.Authors{}, err
		}
	}
	received.ServerVersion, received.HeadID, received.Epoch, received.Name = position.Version, position.HeadID[:], position.Epoch, position.Name
	received.KeyCommitment = position.Commitment
	received.OwnerChain, received.IsEnded = chain, position.IsEnded
	if err := writeLink(ctx, u.deps.Links, id, *link); err != nil {
		return nil, trust.Authors{}, err
	}
	if position.IsEnded {
		return nil, trust.Authors{}, domainshare.ErrEnded
	}
	return position.Keys, authors, nil
}

func (u *PullShare) sealKeys(ctx context.Context, link *vaultlink.Link, shareID []byte, keys domainshare.Keys) error {
	plain, err := u.deps.Codec.EncodeKeys(keys)
	if err != nil {
		return err
	}
	sealed, err := u.deps.Crypto.SealData(ctx, vaultlink.GetStateKeyContext(shareID), plain)
	if err != nil {
		return fmt.Errorf("seal the keys of the share: %w", err)
	}
	link.Received.SealedKeys = sealed
	return nil
}

func (u *PullShare) end(ctx context.Context, id domain.VaultID, link *vaultlink.Link, version uint64) error {
	link.Received.IsEnded = true
	if err := writeLink(ctx, u.deps.Links, id, *link); err != nil {
		return err
	}
	return fmt.Errorf("%w at version %d", domainshare.ErrEnded, version)
}

func toEntryID(raw []byte) ([32]byte, error) {
	if len(raw) != len([32]byte{}) {
		return [32]byte{}, errBadHead
	}
	return [32]byte(raw), nil
}

func writeLink(ctx context.Context, links ports.Links, id domain.VaultID, link vaultlink.Link) error {
	return links.UpdateLink(ctx, id, func(fresh *vaultlink.Link) error {
		fresh.Received, fresh.ServerSeq = link.Received, link.ServerSeq
		return nil
	})
}
