package synctest

import (
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/cloud"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/revokebounds"
)

func (c *Computer) BoundaryDeps() revokebounds.Deps {
	return revokebounds.Deps{
		Catalog: cloud.NewCatalog(c.Cloud, c.Cloud), CatalogFormat: cloud.CatalogFormat{}, Shares: cloud.NewShares(c.Cloud, c.Cloud), ShareFormat: cloud.ShareFormat{},
		Identity: c.Account, Chain: c.Cloud,
	}
}
