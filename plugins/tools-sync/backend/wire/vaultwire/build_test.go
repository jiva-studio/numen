package vaultwire

import (
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/assembly"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/deletions"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/listvaults"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/preview"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/share"
)

// testVaults are the methods over the use cases the tests build from the dependencies of a pass, as the service does.
type testVaults struct {
	*Vaults
	listing listvaults.Deps
}

func newVaults(catalogs assembly.Catalogs, list assembly.Listing, heads preview.Heads) *testVaults {
	listing := list.NewListing()
	return &testVaults{
		Vaults: New(
			NewVaultList(list.NewVaultListUses(listing)),
			NewConnections(catalogs.NewConnectionUses(heads)),
			NewRemovals(catalogs.NewRemovalUses(share.NewCloseShares(assembly.ShareSources{}.NewShareDeps()))),
		),
		listing: listing,
	}
}

func (v *testVaults) SetDeletions(pending ports.PausedStore, resolve *deletions.ResolveDeletions) {
	v.listing.Pending = pending
	v.SetList(listvaults.NewListVaults(v.listing))
	v.SetResolver(resolve)
}
