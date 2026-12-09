package shareinvite

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"path"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/shared/identity"
	domainshare "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

var errChannelID = errors.New("the relay made a channel with an id of another size")

// SharedLink is the link a folder is shared by and the moment it stops working.
type SharedLink struct {
	ID        string
	Link      string
	ExpiresAt time.Time
}

// Start makes the link a folder is shared by.
type Start struct {
	offers   offers
	sharing  ports.FolderSharer
	identity ports.Identity
	random   io.Reader
	server   string
}

// NewStart returns the use case over the dependencies and the hub.
func NewStart(deps Deps, hub *Hub) *Start {
	return &Start{offers: newOffers(deps, hub), sharing: deps.Sharing, identity: deps.Identity, random: deps.Random, server: deps.Server}
}

// Execute makes a channel on the relay and a key for it, and returns the link that holds them. The link works once,
// for as long as the relay keeps the channel and 24 hours at most. The share itself is made when the sharer approves
// the request, so a link that no person uses changes nothing. The folder must be one that may be shared.
func (u *Start) Execute(ctx context.Context, id domain.VaultID, folder string) (SharedLink, error) {
	normalized := domainshare.NormalizeFolder(folder)
	if err := u.sharing.CheckShareable(ctx, id, normalized); err != nil {
		return SharedLink{}, err
	}
	own, err := u.identity.GetPublicIdentity(ctx)
	if err != nil {
		return SharedLink{}, err
	}
	name, err := u.getFolderName(ctx, id, normalized)
	if err != nil {
		return SharedLink{}, err
	}
	chain, err := identity.ParseChain(own.Chain)
	if err != nil {
		return SharedLink{}, err
	}
	channel, err := u.offers.relay.CreateChannel(ctx)
	if err != nil {
		return SharedLink{}, err
	}
	if len(channel.ID) != idSize {
		return SharedLink{}, errChannelID
	}
	expiresAt := channel.ExpiresAt
	if limit := u.offers.clock.Now().Add(MaxLifetime); expiresAt.After(limit) {
		expiresAt = limit
	}
	displayer, payload, err := identity.NewLinkDisplayer(u.random, [idSize]byte(channel.ID), u.server)
	if err != nil {
		return SharedLink{}, fmt.Errorf("make the key of the link: %w", err)
	}
	link, err := u.offers.links.NewLink(domainshare.LinkInvitation{
		Payload: payload, Folder: name, Fingerprint: chain.Root().Fingerprint().String(), ExpiresAt: expiresAt,
	})
	if err != nil {
		return SharedLink{}, err
	}
	made := &offer{
		id: channel.ID, vault: id, folder: normalized, name: name, owner: chain.Root().Fingerprint().String(), expiresAt: expiresAt, displayer: displayer,
		channel: nil, request: nil, invitation: "", isRequestBusy: false, isDone: false,
	}
	if err := u.offers.add(ctx, made); err != nil {
		return SharedLink{}, err
	}
	return SharedLink{ID: hex.EncodeToString(channel.ID), Link: link, ExpiresAt: expiresAt}, nil
}

func (u *Start) getFolderName(ctx context.Context, id domain.VaultID, folder string) (string, error) {
	if folder == "" {
		return u.sharing.GetVaultName(ctx, id)
	}
	return path.Base(folder), nil
}
