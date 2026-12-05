// Package invitation opens the invitation of another account to a share and follows the share log it names.
package invitation

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/shared/identity"
	domainshare "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/trust"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// Deps are what the reader of invitations needs.
type Deps struct {
	Identity    ports.Identity
	Host        ports.Host
	Links       ports.Links
	Shares      ports.ShareLog
	Box         ports.Box
	Codec       domainshare.LogCodec
	ShareFormat domainshare.LogFormat
}

// Reader opens invitations and follows the share logs they name.
type Reader struct{ deps Deps }

// NewReader returns the reader over the dependencies.
func NewReader(deps Deps) *Reader { return &Reader{deps: deps} }

// Open parses the invitation, returns ErrNotForThisAccount for an invitation for another account, and finds the
// received vault of its share.
func (r *Reader) Open(ctx context.Context, text string) (ports.OpenedInvitation, error) {
	invitation, err := domainshare.ParseInvitation(text)
	if err != nil {
		return ports.OpenedInvitation{}, err
	}
	own, err := r.deps.Identity.GetPublicIdentity(ctx)
	if err != nil {
		return ports.OpenedInvitation{}, err
	}
	reader, err := identity.ParseChain(own.Chain)
	if err != nil {
		return ports.OpenedInvitation{}, err
	}
	if reader.Root().Fingerprint() != invitation.ReaderFingerprint {
		return ports.OpenedInvitation{}, domainshare.ErrNotForThisAccount
	}
	ownerChain, err := identity.ParseChain(invitation.OwnerChain)
	if err != nil {
		return ports.OpenedInvitation{}, fmt.Errorf("%w: %w", domainshare.ErrBadCode, err)
	}
	received, err := r.findReceivedLink(ctx, invitation.ShareRootID)
	if err != nil {
		return ports.OpenedInvitation{}, err
	}
	return ports.OpenedInvitation{
		Invitation: invitation, OwnerChain: ownerChain, Reader: reader, VaultID: received.vaultID, Link: received.link, IsReceived: received.isReceived,
	}, nil
}

// receivedLink is the search of the vaults for the one that holds a share: its id and link, and whether one does.
type receivedLink struct {
	vaultID    domain.VaultID
	link       vaultlink.Link
	isReceived bool
}

func (r *Reader) findReceivedLink(ctx context.Context, shareID []byte) (receivedLink, error) {
	vaults, err := r.deps.Host.GetVaults(ctx)
	if err != nil {
		return receivedLink{}, err
	}
	for _, vault := range vaults {
		link, err := r.deps.Links.ReadLink(ctx, vault.ID)
		if errors.Is(err, vaultlink.ErrNotConnected) {
			continue
		}
		if err != nil {
			return receivedLink{}, err
		}
		if link.IsReceived() && link.Received.ShareRootID == hex.EncodeToString(shareID) {
			return receivedLink{vaultID: vault.ID, link: link, isReceived: true}, nil
		}
	}
	return receivedLink{}, nil
}

// Follow verifies the share log of the invitation from its first entry against the chain of the owner the
// invitation names. A share the owner ended is ErrEnded, and one that does not read for this account ErrUnknownShare.
func (r *Reader) Follow(ctx context.Context, o ports.OpenedInvitation) (ports.FollowedLog, error) {
	page, err := r.deps.Shares.GetLog(ctx, o.Invitation.ShareRootID, 0)
	if errors.Is(err, domainshare.ErrNoShare) {
		return ports.FollowedLog{}, domainshare.ErrUnknownShare
	}
	if err != nil {
		return ports.FollowedLog{}, err
	}
	chain := page.OwnerChain
	authors, err := trust.NewOwnerAuthors(o.Invitation.OwnerChain, chain)
	if err != nil {
		return ports.FollowedLog{}, err
	}
	rules := domainshare.Rules{
		ShareRootID: o.Invitation.ShareRootID, Reader: o.Reader.Root().Sign, Authors: authors, Open: r.deps.Box.OpenBox, Codec: r.deps.Codec, Format: r.deps.ShareFormat,
		LogID: trust.GetShareLogID(o.Invitation.ShareRootID),
	}
	follower := domainshare.NewFollower(rules, domainshare.Position{
		VaultID: nil, Version: 0, HeadID: [32]byte{}, Epoch: 0, Commitment: nil, Keys: nil, Name: "", IsActive: false, IsEnded: false,
	})
	if err := follower.Follow(ctx, page.Entries, page.Seal); err != nil {
		return ports.FollowedLog{}, err
	}
	position := follower.GetPosition()
	if position.IsEnded {
		return ports.FollowedLog{}, domainshare.ErrEnded
	}
	if !position.IsActive {
		return ports.FollowedLog{}, domainshare.ErrUnknownShare
	}
	return ports.FollowedLog{Position: position, OwnerChain: chain}, nil
}
