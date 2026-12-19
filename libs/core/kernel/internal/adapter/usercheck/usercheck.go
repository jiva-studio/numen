//go:build (darwin && !ios) || windows

package usercheck

import (
	"context"
	"fmt"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
)

// Check is the check of the system of this machine.
type Check struct{}

// New returns the check of the system of this machine.
func New() Check { return Check{} }

// CheckUser shows the check of the system with reason and returns identity.ErrUserCheckFailed when the person
// did not pass it, closed it or ctx ended first. reason completes the sentence the system starts with the name
// of the app ("Numen is trying to show the recovery words of your identity"). A machine on which the person
// set up no check passes at once.
func (Check) CheckUser(ctx context.Context, reason string) error {
	if err := ctx.Err(); err != nil {
		return newCheckError(err.Error())
	}
	return checkUser(ctx, reason)
}

func newCheckError(detail string) error {
	return fmt.Errorf("%w: %s", identitydomain.ErrUserCheckFailed, detail)
}
