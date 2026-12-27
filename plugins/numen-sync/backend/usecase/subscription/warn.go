package subscription

import (
	"context"
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	domain "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/subscription"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

// WarnDeps are what Warn needs.
type WarnDeps struct {
	Subscriptions ports.Subscriptions
	Health        ports.Health
	// AccountPluginID is the id of Numen Account, which the warning offers to turn on.
	AccountPluginID string
}

// Warn tells, once per round of sync, what the subscription means for the changes.
type Warn struct {
	read            *ReadSubscription
	health          ports.Health
	accountPluginID string
}

// NewWarn returns the use case over the dependencies.
func NewWarn(deps WarnDeps) *Warn {
	return &Warn{read: NewReadSubscription(Deps{Subscriptions: deps.Subscriptions}), health: deps.Health, accountPluginID: deps.AccountPluginID}
}

// Execute reads the subscription from the server, since its end and its grace pass with time and no hint names them, and
// raises the health item in every phase but active, which clears it: a warning while the writes go on until the end of
// the grace, an error once they stop. The item offers to turn on Numen Account, where the subscription is bought. An
// error of the server is returned and leaves the item as it is. A device with no identity, or whose person did not choose
// Numen Sync, has no subscription to warn of: the error is returned and the item is cleared. A refused write raises the
// same text.
func (u *Warn) Execute(ctx context.Context) error {
	state, err := u.read.Execute(ports.WithFreshReads(ctx))
	if errors.Is(err, session.ErrNoIdentity) || errors.Is(err, session.ErrSyncNotChosen) {
		if clearErr := u.health.Clear(ctx, domain.WarningKey); clearErr != nil {
			return clearErr
		}
	}
	if err != nil {
		return fmt.Errorf("read the subscription: %w", err)
	}
	text := domain.GetWarningText(state)
	if text == "" {
		return u.health.Clear(ctx, domain.WarningKey)
	}
	severity := health.Error
	if state.Phase == domain.PhaseGrace {
		severity = health.Warning
	}
	action := health.EnablePlugin(u.accountPluginID, domain.EnableAccountTitle)
	return u.health.Report(ctx, health.Item{Key: domain.WarningKey, Severity: severity, Text: text, Detail: "", Action: action})
}
