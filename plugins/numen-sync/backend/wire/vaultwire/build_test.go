package vaultwire

import (
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/assembly/groups"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/deletions"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/listvaults"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/preview"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/share"
)

// testVaults are the methods over the use cases the tests build from the dependencies of a pass, as the service does.
type testVaults struct {
	*Vaults
	listing listvaults.Deps
}

func newVaults(catalogs groups.Catalogs, list groups.VaultList, heads preview.Heads) *testVaults {
	listing := list.NewListing()
	return &testVaults{
		Vaults: New(
			NewVaultList(list.NewVaultListUses(listing)),
			NewConnections(catalogs.NewConnectionUses(heads)),
			NewRemovals(catalogs.NewRemovalUses(share.NewCloseShares(groups.Shares{}.NewShareDeps()))),
		),
		listing: listing,
	}
}

func (v *testVaults) SetDeletions(pending ports.PausedStore, resolve *deletions.ResolveDeletions) {
	v.listing.Pending = pending
	v.SetList(listvaults.NewListVaults(v.listing))
	v.SetResolver(resolve)
}

func (v *testVaults) SetFailures(failures listvaults.Failures) {
	v.listing.Failures = failures
	v.SetList(listvaults.NewListVaults(v.listing))
}
