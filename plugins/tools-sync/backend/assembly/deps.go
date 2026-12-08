package assembly

import (
	"context"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/assembly/groups"
)

// Deps are what the use cases of the backend are built from, one group for each family of use cases that consume it.
// Choose is optional: it records the choice of Numen Sync when the person opens the folders shared with this account.
type Deps struct {
	Catalogs       groups.Catalogs
	VaultList      groups.VaultList
	Keys           groups.Keys
	Shares         groups.Shares
	ReceivedShares groups.ReceivedShares
	Subscription   groups.Subscription
	Recovery       groups.Recovery
	Choose         Chooser
}

// Chooser records that the person chose Numen Sync on this device.
type Chooser interface {
	Execute(ctx context.Context) error
}
