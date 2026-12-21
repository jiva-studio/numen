// Package errorwire turns the errors of the methods into the codes and texts the frontend reads. The person reads a plain
// sentence only: an error that is not in the table gets one generic sentence, and its chain goes to the log.
package errorwire

import (
	"context"
	"errors"
	"log/slog"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/domain/subscription"
)

// GenericText is what the person reads for a failure that has no entry in the table.
const GenericText = "Something went wrong with the account. Try again; if it fails again, look at the log of the plugin."

type entry struct {
	target error
	code   server.ErrorCode
	text   string
}

func getEntries() []entry {
	return []entry{
		{session.ErrUnreachable, server.CodeUnavailable, "Can't connect right now. Check your internet connection and try again."},
		{context.DeadlineExceeded, server.CodeUnavailable, "The account server did not answer in time. Try again."},
		{session.ErrRateLimited, server.CodeUnavailable, "The account server is busy. Try again in a minute."},
		{session.ErrNoServer, server.CodeUnavailable, "No account server is set. Enter the server address in the settings of Numen Account."},
		{
			session.ErrInsecureAddress, server.CodeInvalidArgument,
			"The server address must start with https://, or be an http address on this computer. Check the server address in the settings of Numen Account.",
		},
		{subscription.ErrAlreadySubscribed, server.CodeAlreadyExists, "The account has a subscription already."},
		{subscription.ErrSamePlan, server.CodeAlreadyExists, "The account has this plan already."},
		{subscription.ErrUnknownPlan, server.CodeInvalidArgument, "The server does not sell this plan. Choose another plan."},
		{subscription.ErrBillingUnavailable, server.CodeFailedPrecondition, "This account server does not sell subscriptions."},
		{subscription.ErrNoActiveSubscription, server.CodeFailedPrecondition, "The account has no subscription to change."},
		{session.ErrNoIdentity, server.CodeFailedPrecondition, "This computer has no identity. Create an identity or restore one in Identity and licenses."},
		{session.ErrKeyStore, server.CodeFailedPrecondition, "Could not read this device's identity. Check the system keychain."},
		{session.ErrUnauthenticated, server.CodeFailedPrecondition, "The server did not accept the sign-in of this computer. Try again later."},
		{session.ErrUpdateRequired, server.CodeFailedPrecondition, "The account server needs a newer version of Numen. Update Numen."},
	}
}

// Failures remembers the last error logged for each operation.
type Failures struct {
	mu   sync.Mutex
	last map[string]string
}

// NewFailures returns an empty Failures.
func NewFailures() *Failures { return &Failures{mu: sync.Mutex{}, last: map[string]string{}} }

// Describe returns the code and the plain text of the failure of an operation. It writes the full error to the log when
// the failure has no plain text of its own.
func (f *Failures) Describe(ctx context.Context, operation string, err error) (server.ErrorCode, string) {
	if errors.As(err, new(session.DeviceRevokedError)) {
		return server.CodeFailedPrecondition, "This computer was removed from the identity. Restore the identity or link this computer again."
	}
	for _, one := range getEntries() {
		if errors.Is(err, one.target) {
			return one.code, one.text
		}
	}
	if f.isNew(operation, err) {
		slog.WarnContext(ctx, "a method of Numen Account failed", "operation", operation, "error", err)
	}
	return server.CodeInternal, GenericText
}

func (f *Failures) isNew(operation string, err error) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.last[operation] == err.Error() {
		return false
	}
	f.last[operation] = err.Error()
	return true
}
