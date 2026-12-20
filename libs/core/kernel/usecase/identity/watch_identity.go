package identity

import "context"

// WatchIdentity reports to its caller when the identity of this device may have changed: the record is written or
// deleted, as when a chain that removes this device is adopted, or the restore in progress changes.
type WatchIdentity struct {
	changes changeSource
}

// NewWatchIdentity returns the use case over the progress of the deps.
func NewWatchIdentity(d Deps) *WatchIdentity {
	return &WatchIdentity{changes: d.progress.changes}
}

// Execute calls changed once at the start and again after each change, until ctx ends or changed fails. One call after
// changed returns covers every change made while it ran.
func (u *WatchIdentity) Execute(ctx context.Context, changed func() error) error {
	pending := make(chan struct{}, 1)
	stop := u.changes.watch(func() {
		select {
		case pending <- struct{}{}:
		default:
		}
	})
	defer stop()
	if err := changed(); err != nil {
		return err
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-pending:
			if err := changed(); err != nil {
				return err
			}
		}
	}
}
