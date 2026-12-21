// Package choice records that the person chose on this device to use the account server for the identity: before the
// choice nothing of the identity goes to the server.
package choice

import (
	"context"

	"github.com/jiva-studio/numen/plugins/numen-account/backend/ports"
)

// Deps are what the use cases need. Wake is optional: it ends the wait of the chain loop, so the chain of the server
// reaches the core right after the choice.
type Deps struct {
	Identity ports.Identity
	Choices  ports.Choices
	Wake     func()
}

// Choose records the choice for the identity of this device.
type Choose struct{ deps Deps }

// NewChoose returns the use case over the dependencies.
func NewChoose(deps Deps) *Choose { return &Choose{deps: deps} }

// Execute records the choice and wakes the chain loop when the choice is new. A device with no identity gets
// session.ErrNoIdentity.
func (u *Choose) Execute(ctx context.Context) error {
	public, err := u.deps.Identity.GetPublicIdentity(ctx)
	if err != nil {
		return err
	}
	isChosen, err := u.deps.Choices.IsChosen(ctx, public.AccountFingerprint)
	if err != nil || isChosen {
		return err
	}
	if err := u.deps.Choices.Choose(ctx, public.AccountFingerprint); err != nil {
		return err
	}
	if u.deps.Wake != nil {
		u.deps.Wake()
	}
	return nil
}
