package assembly

import "github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/cloud"

// Clouds are the APIs of the sync server and, for the chain and the subscription, of the sign-in server.
type Clouds struct {
	Catalog      *cloud.CatalogAPI
	Revisions    *cloud.RevisionAPI
	Blobs        *cloud.BlobAPI
	Account      *cloud.AccountAPI
	Subscription *cloud.SubscriptionAPI
	Restore      *cloud.RestoreAPI
	Shares       *cloud.ShareAPI
	Watch        *cloud.WatchAPI
	Hints        *cloud.SubscriptionHints
}

// NewClouds returns the APIs over the configuration, without hints.
func NewClouds(cfg cloud.Config) Clouds {
	return Clouds{
		Catalog: cloud.NewCatalogAPI(cfg), Revisions: cloud.NewRevisionAPI(cfg), Blobs: cloud.NewBlobAPI(cfg), Account: cloud.NewAccountAPI(cfg),
		Subscription: cloud.NewSubscriptionAPI(cfg), Restore: cloud.NewRestoreAPI(cfg), Shares: cloud.NewShareAPI(cfg), Watch: cloud.NewWatchAPI(cfg), Hints: nil,
	}
}
