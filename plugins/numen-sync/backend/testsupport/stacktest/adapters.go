package stacktest

import (
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/cloud"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/hoststore"
)

// Cloud is every API of the sync server a computer reaches, in one value a test passes wherever one of them is asked for.
type Cloud struct {
	*cloud.CatalogAPI
	*cloud.RevisionAPI
	*cloud.BlobAPI
	*cloud.AccountAPI
	*cloud.SubscriptionAPI
	*cloud.RestoreAPI
	*cloud.ShareAPI
	*cloud.WatchAPI
}

// NewCloudFor returns every API of the server of the config.
func NewCloudFor(cfg cloud.Config) *Cloud {
	return &Cloud{
		CatalogAPI: cloud.NewCatalogAPI(cfg), RevisionAPI: cloud.NewRevisionAPI(cfg), BlobAPI: cloud.NewBlobAPI(cfg), AccountAPI: cloud.NewAccountAPI(cfg),
		SubscriptionAPI: cloud.NewSubscriptionAPI(cfg), RestoreAPI: cloud.NewRestoreAPI(cfg), ShareAPI: cloud.NewShareAPI(cfg), WatchAPI: cloud.NewWatchAPI(cfg),
	}
}

// State is every store of a computer over the files of its vaults, in one value a test passes wherever one of them is
// asked for.
type State struct {
	*hoststore.Links
	*hoststore.Progress
	*hoststore.Removals
	*hoststore.Account
}

// NewState returns every store over the files.
func NewState(files *hoststore.State) *State {
	return &State{Links: hoststore.NewLinks(files), Progress: hoststore.NewProgress(files), Removals: hoststore.NewRemovals(files), Account: hoststore.NewAccount(files)}
}
