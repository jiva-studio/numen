package receive

import (
	"context"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/shared/identity"
	domainshare "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/receive/sharepull"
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

// Deps are what the use cases of receiving need. The use cases take the shares, the box, the format of the share
// log, the crypto, the identity, the host and the links of the pull.
type Deps struct {
	Pull     sharepull.Deps
	Statuses ports.Statuses
	Vaults   ports.VaultList
	Folders  ports.Folders
	Clock    ports.Clock
	Locker   ports.VaultLocker
}

// ReaderCode is the code a person gives the owner of a share, and the fingerprint of its account.
type ReaderCode struct {
	Code        string
	Fingerprint string
}

// GetReaderCode makes the reader code of this account.
type GetReaderCode struct{ identity ports.Identity }

// NewGetReaderCode returns the use case over the dependencies.
func NewGetReaderCode(deps Deps) *GetReaderCode { return &GetReaderCode{identity: deps.Pull.Identity} }

// Execute returns the chain of this account as a code, with the fingerprint the two people compare.
func (u *GetReaderCode) Execute(ctx context.Context) (ReaderCode, error) {
	own, err := u.identity.GetPublicIdentity(ctx)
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

type ListReceivedShares struct {
	host     ports.Host
	links    ports.Links
	statuses ports.Statuses
}

// NewListReceivedShares returns the use case over the dependencies.
func NewListReceivedShares(deps Deps) *ListReceivedShares {
	return &ListReceivedShares{host: deps.Pull.Host, links: deps.Pull.Links, statuses: deps.Statuses}
}

// Execute returns the received shares in the order of the vault list.
func (u *ListReceivedShares) Execute(ctx context.Context) ([]ReceivedShare, error) {
	vaults, err := u.host.GetVaults(ctx)
	if err != nil {
		return nil, err
	}
	var listed []ReceivedShare
	for _, vault := range vaults {
		link, isReceived, err := sharepull.ReadReceivedLink(ctx, u.links, vault.ID)
		if err != nil {
			return nil, err
		}
		if !isReceived {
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
	status, err := u.statuses.ReadStatus(ctx, vault.ID)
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
