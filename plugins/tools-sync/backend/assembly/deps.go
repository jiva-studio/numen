package assembly

import (
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/assembly/groups"
)

// Deps are what the use cases of the backend are built from, one group for each family of use cases that consume it.
type Deps struct {
	Catalogs       groups.Catalogs
	VaultList      groups.VaultList
	Keys           groups.Keys
	Shares         groups.Shares
	ReceivedShares groups.ReceivedShares
	Subscription   groups.Subscription
	Recovery       groups.Recovery
}

