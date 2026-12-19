// Package subscription reads the subscription of the account and tells the person, in the health items of the plugin,
// what an ended subscription means for the changes. Numen Account sells and manages the subscription.
package subscription

import (
	"context"

	domain "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/subscription"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// Deps are what ReadSubscription needs.
type Deps struct {
	Subscriptions ports.Subscriptions
}

// ReadSubscription reads the subscription of the account from the server.
type ReadSubscription struct{ deps Deps }

// NewReadSubscription returns the use case over the dependencies.
func NewReadSubscription(deps Deps) *ReadSubscription { return &ReadSubscription{deps: deps} }

// Execute returns the subscription. A phase this code does not know is an error.
func (u *ReadSubscription) Execute(ctx context.Context) (domain.State, error) {
	return u.deps.Subscriptions.GetSubscription(ctx)
}
