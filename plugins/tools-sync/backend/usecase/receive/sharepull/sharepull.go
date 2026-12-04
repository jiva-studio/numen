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
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/restore"
	domainshare "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/trust"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/receive/pullstate"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/receive/sharelog"
)

var (
	errNotReceived = errors.New("the vault is not a received share")
	errBadHead     = errors.New("the head of the share log kept in the link is not an entry id")
)

// Deps are what pulling a received share needs.
type Deps struct {
	Shares         ports.ShareReader
	ShareFormat    domainshare.LogFormat
	RevisionFormat note.ShareRevisionFormat
	Opener         ports.BlobOpener
	Crypto         ports.Crypto
	Box            ports.Box
	Identity       ports.Identity
	Host           ports.Host
	Notes          ports.NoteHost
	Links          ports.Links
	Records        ports.Records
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
// server. A share the owner ended stops the pass with ErrEnded and keeps the files.
func (u *PullShare) Execute(ctx context.Context, id domain.VaultID) (restore.PullResult, error) {
	link, isReceived, err := ReadReceivedLink(ctx, u.deps.Links, id)
	if err != nil {
		return restore.PullResult{}, err
	}
	if !isReceived {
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
	state := pullstate.New(records)
	err = u.pull(ctx, id, &link, share, state)
	if ended, isEnded := errors.AsType[domainshare.EndedError](err); isEnded {
		err = u.end(ctx, id, &link, ended.Version)
	}
	return state.GetResult(), err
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
	keys, err := domainshare.ParseKeys(plain)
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
	position, authors, err := sharelog.NewFollower(u.deps.Box, u.deps.ShareFormat).Follow(ctx, sharelog.Request{
		ShareRootID: share.rootID, Reader: share.reader, StoredChain: received.OwnerChain, ServedChain: chain, Entries: entries, Seal: page.Seal,
		From: domainshare.Position{
			VaultID: received.VaultID, Version: received.ServerVersion, HeadID: headID, Epoch: received.Epoch, Commitment: received.KeyCommitment,
			Keys: share.keys, Name: received.Name, IsActive: true, IsEnded: false,
		},
	})
	if err != nil {
		return nil, trust.Authors{}, err
	}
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
	plain, err := keys.Encode()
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

// ReadReceivedLink returns the link of the vault and true when the vault is a received share, and false when it is
// not connected or is connected another way.
func ReadReceivedLink(ctx context.Context, links ports.Links, id domain.VaultID) (vaultlink.Link, bool, error) {
	link, err := links.ReadLink(ctx, id)
	if err != nil {
		if errors.Is(err, vaultlink.ErrNotConnected) {
			return vaultlink.Link{}, false, nil
		}
		return vaultlink.Link{}, false, err
	}
	if link.Kind != vaultlink.KindReceived || link.Received == nil {
		return vaultlink.Link{}, false, nil
	}
	return link, true, nil
}
