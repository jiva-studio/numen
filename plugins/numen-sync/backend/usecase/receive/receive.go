package receive

import (
	"context"
	"errors"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/restore"
	domainshare "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

// The states of a received share.
const (
	// StateReceiving is a share that was not synced yet.
	StateReceiving = "receiving"
	// StateReady is a share synced at least once.
	StateReady = "ready"
	// StateEnded is a share the owner ended.
	StateEnded = "ended"
)

// Invitations opens the invitations of other accounts and follows the share logs they name.
type Invitations interface {
	Open(ctx context.Context, text string) (ports.OpenedInvitation, error)
	Follow(ctx context.Context, o ports.OpenedInvitation) (ports.FollowedLog, error)
}

// Puller brings the files of a received share into its vault.
type Puller interface {
	Execute(ctx context.Context, id domain.VaultID) (restore.PullResult, error)
}

// Deps are what the use cases of receiving need.
type Deps struct {
	Identity    ports.Identity
	Host        ports.Host
	Links       ports.Links
	Statuses    ports.Statuses
	Invitations Invitations
	Pull        Puller
	Crypto      ports.Crypto
	Folders     ports.Folders
	Vaults      ports.VaultList
	Locker      ports.VaultLocker
	Clock       ports.Clock
	Codec       domainshare.LogCodec
}

type base struct{ deps Deps }

// ReaderCode is the code a person gives the owner of a share, and the fingerprint of its account.
type ReaderCode struct {
	Code        string
	Fingerprint string
}

// GetReaderCode makes the reader code of this account.
type GetReaderCode struct{ base }

// NewGetReaderCode returns the use case over the dependencies.
func NewGetReaderCode(deps Deps) *GetReaderCode { return &GetReaderCode{base: base{deps: deps}} }

// Execute returns the chain of this account as a code, with the fingerprint the two people compare.
func (u *GetReaderCode) Execute(ctx context.Context) (ReaderCode, error) {
	own, err := u.deps.Identity.GetPublicIdentity(ctx)
	if err != nil {
		return ReaderCode{}, err
	}
	chain, err := identity.ParseChain(own.Chain)
	if err != nil {
		return ReaderCode{}, err
	}
	return ReaderCode{Code: domainshare.NewReaderCode(own.Chain), Fingerprint: chain.Root().Fingerprint().String()}, nil
}

// ReceivedShare is a share this computer received: its vault, the owner and how its last pass ended.
type ReceivedShare struct {
	VaultID          domain.VaultID
	Name             string
	OwnerFingerprint string
	State            string
	LastSyncedAt     time.Time
	ConflictCount    int
}

type ListReceivedShares struct{ base }

// NewListReceivedShares returns the use case over the dependencies.
func NewListReceivedShares(deps Deps) *ListReceivedShares {
	return &ListReceivedShares{base: base{deps: deps}}
}

// Execute returns the received shares in the order of the vault list.
func (u *ListReceivedShares) Execute(ctx context.Context) ([]ReceivedShare, error) {
	vaults, err := u.deps.Host.GetVaults(ctx)
	if err != nil {
		return nil, err
	}
	var listed []ReceivedShare
	for _, vault := range vaults {
		link, err := u.deps.Links.ReadLink(ctx, vault.ID)
		if errors.Is(err, vaultlink.ErrNotConnected) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !link.IsReceived() {
			continue
		}
		one, err := u.describe(ctx, vault, link)
		if err != nil {
			return nil, err
		}
		listed = append(listed, one)
	}
	return listed, nil
}

func (u *ListReceivedShares) describe(ctx context.Context, vault domain.Vault, link vaultlink.Link) (ReceivedShare, error) {
	status, err := u.deps.Statuses.ReadStatus(ctx, vault.ID)
	if err != nil {
		return ReceivedShare{}, err
	}
	state := StateReady
	switch {
	case link.Received.IsEnded:
		state = StateEnded
	case status.LastSyncedAt.IsZero():
		state = StateReceiving
	}
	chain, err := identity.ParseChain(link.Received.OwnerChain)
	if err != nil {
		return ReceivedShare{}, err
	}
	return ReceivedShare{
		VaultID: vault.ID, Name: vault.Name, OwnerFingerprint: chain.Root().Fingerprint().String(), State: state, LastSyncedAt: status.LastSyncedAt,
		ConflictCount: status.ConflictCount,
	}, nil
}

func getStatus(result restore.PullResult, now time.Time) ports.Status {
	return ports.Status{LastSyncedAt: now, ConflictCount: len(result.Conflicts), IsKeyPending: false}
}
