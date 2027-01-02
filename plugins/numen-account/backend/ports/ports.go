// Package ports holds the interfaces the use cases of Numen Account need, in their own words.
package ports

import (
	"context"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/account"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/domain/feedback"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/domain/relay"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/domain/subscription"
)

// Identity is the identity of this device.
type Identity interface {
	GetPublicIdentity(ctx context.Context) (session.Identity, error)
	SignAsDevice(ctx context.Context, message []byte) ([]byte, error)
}

// Chain is the chain of devices of the account the server stores.
type Chain interface {
	GetAccountChain(ctx context.Context) ([]byte, error)
	AppendChain(ctx context.Context, chain []byte) ([]byte, error)
}

// Revokes is what the server does for the removal of a device: it ends the sessions of the device at once, and names
// the head of each log of the account that holds an entry of the device.
type Revokes interface {
	EndDeviceSessions(ctx context.Context, deviceSignKey []byte) error
	GetRevokeBoundaries(ctx context.Context, deviceSignKey []byte) ([]LogPosition, error)
}

// Health is where the plugin says what does not work. Reporting is best effort.
type Health interface {
	Report(ctx context.Context, item health.Item) error
	Clear(ctx context.Context, key string) error
}

// Clock reads the time and waits.
type Clock interface {
	Now() time.Time
	Wait(ctx context.Context, d time.Duration) error
}

// Jitter picks random durations.
type Jitter interface {
	// Pick returns a duration from 0 to limit, both included.
	Pick(limit time.Duration) time.Duration
}

// Subscriptions is the subscription of the account on the server.
type Subscriptions interface {
	GetSubscription(ctx context.Context) (subscription.State, error)
	ListPlans(ctx context.Context, isPublic bool) ([]subscription.Plan, error)
	ChangePlan(ctx context.Context, plan, requestID string) (subscription.State, error)
	LinkSubscription(ctx context.Context, licenseKey string) (subscription.State, error)
	UnlinkSubscription(ctx context.Context, requestID string) (subscription.State, error)
}

// Renewals takes back the cancellation of the subscription of the account, so it renews again.
type Renewals interface {
	ResumeSubscription(ctx context.Context, requestID string) (subscription.State, error)
}

// Shop opens the checkout and billing portal for the account.
type Shop interface {
	CreateCheckout(ctx context.Context, plan, requestID string) (string, error)
	CreatePortalSession(ctx context.Context) (string, error)
}

// StorePurchases is what the server does for a purchase in an app store.
type StorePurchases interface {
	// PrepareStorePurchase returns the id the app gives to the store with the purchase.
	PrepareStorePurchase(ctx context.Context, plan string, store subscription.Store) (string, error)
	ReportStorePurchase(ctx context.Context, store subscription.Store, purchaseToken string) (subscription.State, error)
	// RestoreStorePurchase moves the subscription of the purchase to the account, also from another one.
	RestoreStorePurchase(ctx context.Context, store subscription.Store, purchaseToken string) (subscription.State, error)
}

// FeedbackServer takes what a person sends about the app.
type FeedbackServer interface {
	SendFeedback(ctx context.Context, item feedback.Item) error
}

// Choices are the accounts whose person chose on this device to use the account server: they opened the plans, paid,
// linked a license key, linked or removed a device, or restored an identity the server holds.
type Choices interface {
	IsChosen(ctx context.Context, account string) (bool, error)
	Choose(ctx context.Context, account string) error
}

// SignIns counts the sign-ins of this device to the account server that succeeded.
type SignIns interface {
	// CountSignIns returns how many sign-ins succeeded so far.
	CountSignIns() uint64
	// WatchSignIn returns a channel that closes once more than count sign-ins succeeded.
	WatchSignIn(count uint64) <-chan struct{}
}

// LinkWork is what the core of this device wants carried for its pending link.
type LinkWork = account.LinkWork

// LinkCore is the pending link of the core of this device, as a courier carries it.
type LinkCore interface {
	GetLinkWork(ctx context.Context, sinceVersion uint64, wait time.Duration) (account.LinkWork, error)
	SetLinkChannel(ctx context.Context, id []byte) error
	PutLinkInbound(ctx context.Context, blob []byte) error
}

// LogPosition is the head of a log that a revoke records.
type LogPosition = account.LogPosition

// RevokeProgress is how the revoke of a device goes at the server.
type RevokeProgress = account.RevokeProgress

// The progress of a revoke at the server.
const (
	RevokeHeld          = account.RevokeHeld
	RevokeSignedOut     = account.RevokeSignedOut
	RevokeFailed        = account.RevokeFailed
	RevokeBoundaryStale = account.RevokeBoundaryStale
)

// ChainPublish is the chain the core wants the server to hold, and the revoke that waits for its boundaries.
type ChainPublish = account.ChainPublish

// ChainCore is the chain of this device that the core keeps and the courier publishes.
type ChainCore interface {
	GetChainPublish(ctx context.Context) (ChainPublish, error)
	PutChainPublished(ctx context.Context, accepted bool, latest []byte) error
	AdoptChain(ctx context.Context, chain []byte) error
	PutRevokeProgress(ctx context.Context, device []byte, progress RevokeProgress, detail string) error
}

// Relay is the link relay of the account server.
type Relay interface {
	CreateChannel(ctx context.Context) (relay.Channel, error)
	SendMessage(ctx context.Context, channelID []byte, to relay.Side, body []byte) (uint32, error)
	WaitMessages(ctx context.Context, channelID []byte, reader relay.Side, afterSeq uint32, wait time.Duration) (relay.Messages, error)
	CloseChannel(ctx context.Context, channelID []byte) error
}

// DeleteChallenges is where this device gets the challenge it signs to delete its account.
type DeleteChallenges interface {
	GetAccountDeleteChallenge(ctx context.Context, deviceSignKey []byte) (session.Challenge, error)
}

// AccountData is what the server holds of the account, and the deletion of it.
type AccountData interface {
	DeleteAccount(ctx context.Context, challengeID, signature []byte) error
	ExportAccount(ctx context.Context) ([]byte, error)
}

// Deletion is whether this device deleted the account since its last sign-in.
type Deletion interface {
	IsDeleted() bool
	SetDeleted()
}

// Backups is the record of the server that the identity of the account is backed up. GetBackedUpAt returns the zero time
// while there is none.
type Backups interface {
	GetBackedUpAt(ctx context.Context) (time.Time, error)
	MarkBackedUp(ctx context.Context) (time.Time, error)
}
