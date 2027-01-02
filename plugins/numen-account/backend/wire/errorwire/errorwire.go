// Package errorwire turns the errors of the methods into the codes and the keys of the sentences the frontend reads. The
// person reads a plain sentence only: an error that is not in the table gets the key of one generic sentence, and its
// chain goes to the log.
package errorwire

import (
	"context"
	"errors"
	"log/slog"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/domain/feedback"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/domain/subscription"
)

// entry is a known failure: its code, and the key of its sentence in the locale files.
type entry struct {
	target error
	code   server.ErrorCode
	key    string
}

func getEntries() []entry {
	return []entry{
		{feedback.ErrNotTaken, server.CodeUnavailable, "error.feedbackNotTaken"},
		{session.ErrUnreachable, server.CodeUnavailable, "error.unreachable"},
		{context.DeadlineExceeded, server.CodeUnavailable, "error.serverTimeout"},
		{session.ErrRateLimited, server.CodeUnavailable, "error.serverBusy"},
		{session.ErrNoServer, server.CodeUnavailable, "error.noServer"},
		{session.ErrInsecureAddress, server.CodeInvalidArgument, "error.insecureAddress"},
		{subscription.ErrAlreadySubscribed, server.CodeAlreadyExists, "error.alreadySubscribed"},
		{subscription.ErrSamePlan, server.CodeAlreadyExists, "error.samePlan"},
		{subscription.ErrUnknownPlan, server.CodeInvalidArgument, "error.unknownPlan"},
		{subscription.ErrBillingUnavailable, server.CodeFailedPrecondition, "key.refusal.billingUnavailable"},
		{subscription.ErrNoActiveSubscription, server.CodeFailedPrecondition, "error.noSubscription"},
		{session.ErrNoIdentity, server.CodeFailedPrecondition, "error.noIdentity"},
		{session.ErrKeyStore, server.CodeFailedPrecondition, "error.keyStoreFailed"},
		{session.ErrUnauthenticated, server.CodeFailedPrecondition, "error.signInRefused"},
		{session.ErrAccountDeleted, server.CodeFailedPrecondition, "cloudData.deleted"},
		{session.ErrUpdateRequired, server.CodeFailedPrecondition, "error.updateRequired"},
	}
}

// Failures remembers the last error logged for each operation.
type Failures struct {
	mu   sync.Mutex
	last map[string]string
}

// NewFailures returns an empty Failures.
func NewFailures() *Failures { return &Failures{mu: sync.Mutex{}, last: map[string]string{}} }

// Describe returns the failure of an operation as the frontend reads it: the code and the key of its sentence. It writes
// the full error to the log when the failure is not a known one.
func (f *Failures) Describe(ctx context.Context, operation string, err error) *server.APIError {
	return f.DescribeAs(ctx, operation, err, "error.unknown")
}

// DescribeAs is Describe with the key of the sentence for a failure that is not a known one.
func (f *Failures) DescribeAs(ctx context.Context, operation string, err error, unknownKey string) *server.APIError {
	failure, isKnown := findFailure(err)
	if !isKnown && f.isNew(operation, err) {
		slog.WarnContext(ctx, "a method of Numen Account failed", "operation", operation, "error", err)
	}
	if !isKnown {
		return server.NewAPIError(server.CodeInternal, unknownKey)
	}
	return failure
}

// DescribeHealth returns the key of what a health item says about the failure of an operation, and writes the full error
// to the log.
func (f *Failures) DescribeHealth(ctx context.Context, operation string, err error) string {
	if f.isNew(operation, err) {
		slog.WarnContext(ctx, "the work of Numen Account failed", "operation", operation, "error", err)
	}
	failure, _ := findFailure(err)
	return failure.Message
}

func findFailure(err error) (failure *server.APIError, isKnown bool) {
	if errors.As(err, new(session.DeviceRevokedError)) {
		return server.NewAPIError(server.CodeFailedPrecondition, "error.deviceRemoved"), true
	}
	for _, one := range getEntries() {
		if errors.Is(err, one.target) {
			return server.NewAPIError(one.code, one.key), true
		}
	}
	return server.NewAPIError(server.CodeInternal, "error.unknown"), false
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
