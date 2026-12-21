// Package backup reads and makes the record of the account server that the identity of the account is backed up, which
// every device of the account reads.
package backup

import (
	"context"
	"time"

	"github.com/jiva-studio/numen/plugins/numen-account/backend/ports"
)

// Deps are what the use cases need.
type Deps struct {
	Identity ports.Identity
	Backups  ports.Backups
}

// ReadBackup reads when the identity of the account was first backed up.
type ReadBackup struct{ deps Deps }

// NewReadBackup returns the use case over the dependencies.
func NewReadBackup(deps Deps) *ReadBackup { return &ReadBackup{deps: deps} }

// Execute returns the time of the record, the zero time while there is none. A device with no identity gets
// session.ErrNoIdentity and the server is not asked.
func (u *ReadBackup) Execute(ctx context.Context) (time.Time, error) {
	if _, err := u.deps.Identity.GetPublicIdentity(ctx); err != nil {
		return time.Time{}, err
	}
	return u.deps.Backups.GetBackedUpAt(ctx)
}

// MarkBackedUp records at the server that the identity of the account is backed up.
type MarkBackedUp struct{ deps Deps }

// NewMarkBackedUp returns the use case over the dependencies.
func NewMarkBackedUp(deps Deps) *MarkBackedUp { return &MarkBackedUp{deps: deps} }

// Execute returns the time of the first record. A device with no identity gets session.ErrNoIdentity and the server is
// not asked.
func (u *MarkBackedUp) Execute(ctx context.Context) (time.Time, error) {
	if _, err := u.deps.Identity.GetPublicIdentity(ctx); err != nil {
		return time.Time{}, err
	}
	return u.deps.Backups.MarkBackedUp(ctx)
}
