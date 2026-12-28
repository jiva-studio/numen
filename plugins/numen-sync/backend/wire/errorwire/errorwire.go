// Package errorwire turns the errors of the methods into the codes and the keys of the sentences the frontend reads. The
// person reads a plain sentence only: an error that is not in the table gets the key of one generic sentence, and its
// chain goes to the log.
package errorwire

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strconv"
	"strings"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	sessiondomain "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/subscription"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/fetchfile"
)

const (
	keyGeneric = "error.unknown"
	keyStalled = "error.stalled"
	keyNoPlan  = "error.noPlan"
)

// Describe returns the failure of an operation as the frontend reads it: the code, and the key and the params of its
// sentence. It writes the full error to the log when the failure is not a known one.
func (f *Failures) Describe(ctx context.Context, operation string, err error) *server.APIError {
	failure, isKnown := findFailure(err)
	if !isKnown && f.isNew(operation, err) {
		slog.WarnContext(ctx, "a method of Numen Sync failed", "operation", operation, "error", err)
	}
	return failure
}

// GetDetail returns the key of what the health item of a failed pass says about the failure, and its params: the wait
// before the next pass where the server limits the calls, else the sentence a method answers.
func GetDetail(err error) (detail string, params map[string]string) {
	if limited, isLimited := errors.AsType[sessiondomain.RateLimitedError](err); isLimited {
		return "health.serverBusyWait", map[string]string{"minutes": strconv.Itoa(sessiondomain.GetBusyMinutes(limited.RetryAfter))}
	}
	failure := GetFailure(err)
	return failure.Message, failure.Params
}

// NewDescriber returns the function that says what GetDetail says about a failure of the operation, and writes the full
// error to the log.
func (f *Failures) NewDescriber(operation string) func(ctx context.Context, err error) (detail string, params map[string]string) {
	return func(ctx context.Context, err error) (detail string, params map[string]string) {
		if f.isNew(operation, err) {
			slog.WarnContext(ctx, "the work of Numen Sync failed", "operation", operation, "error", err)
		}
		return GetDetail(err)
	}
}

// GetFailure returns the failure as Describe does, and writes nothing to the log.
func GetFailure(err error) *server.APIError {
	failure, _ := findFailure(err)
	return failure
}

func findFailure(err error) (failure *server.APIError, isKnown bool) {
	if failure := findFailureWithParams(err); failure != nil {
		return failure, true
	}
	if errors.As(err, new(sessiondomain.DeviceRevokedError)) {
		return server.NewAPIError(server.CodeInternal, "error.deviceRemoved"), true
	}
	for _, one := range getEntries() {
		if errors.Is(err, one.target) {
			return server.NewAPIError(one.code, one.key), true
		}
	}
	return server.NewAPIError(server.CodeInternal, keyGeneric), false
}

func findFailureWithParams(err error) *server.APIError {
	var nesting share.NestingError
	var missing vaultlink.FolderMissingError
	var restricted transfer.AccountRestrictedError
	failure := server.NewAPIError(server.CodeFailedPrecondition, "")
	switch {
	case errors.As(err, &nesting):
		failure.Message, failure.Params = getNestingKey(nesting), map[string]string{"folder": nesting.Folder, "shared": nesting.Shared}
	case errors.As(err, &missing):
		failure.Message, failure.Params = "error.folderMissing", map[string]string{"name": missing.Name, "path": missing.Path}
	case errors.As(err, new(transfer.QuotaExceededError)):
		failure.Message = "error.storageFull"
	case errors.As(err, &restricted) && restricted.ReasonCode != "":
		failure.Message, failure.Params = "error.accountRestrictedReason", map[string]string{"reason": restricted.ReasonCode}
	case errors.As(err, &restricted):
		failure.Message = "error.accountRestricted"
	default:
		return nil
	}
	return failure
}

func getNestingKey(nesting share.NestingError) string {
	isVault := nesting.Folder == ""
	switch {
	case errors.Is(nesting.Kind, share.ErrHoldsShare) && isVault:
		return "error.vaultHoldsShare"
	case errors.Is(nesting.Kind, share.ErrHoldsShare):
		return "error.folderHoldsShare"
	case isVault:
		return "error.vaultSharedAlready"
	case strings.EqualFold(nesting.Folder, nesting.Shared):
		return "error.folderSharedAlready"
	case nesting.Shared == "":
		return "error.folderInSharedVault"
	default:
		return "error.folderInSharedFolder"
	}
}

// entry is a known failure: its code, and the key of its sentence in the locale files.
type entry struct {
	target error
	code   server.ErrorCode
	key    string
}

func getEntries() []entry {
	return append([]entry{
		{sessiondomain.ErrUnreachable, server.CodeUnavailable, "error.unreachable"},
		{transfer.ErrUploadReservationsFull, server.CodeUnavailable, "health.uploadsUnfinished"},
		{transfer.ErrTransferStalled, server.CodeUnavailable, keyStalled},
		{io.ErrUnexpectedEOF, server.CodeUnavailable, keyStalled},
		{context.Canceled, server.CodeUnavailable, "error.transferCanceled"},
		{context.DeadlineExceeded, server.CodeUnavailable, keyStalled},
		{sessiondomain.ErrNoServer, server.CodeUnavailable, "error.noServer"},
		{sessiondomain.ErrInsecureAddress, server.CodeInvalidArgument, "error.insecureAddress"},
		{subscription.ErrAlreadySubscribed, server.CodeAlreadyExists, "error.alreadySubscribed"},
		{subscription.ErrSamePlan, server.CodeAlreadyExists, "error.samePlan"},
		{subscription.ErrUnknownPlan, server.CodeInvalidArgument, "error.unknownPlan"},
		{fetchfile.ErrBlobMissing, server.CodeNotFound, "error.fileNotHeld"},
		{host.ErrNotExist, server.CodeNotFound, "error.fileGone"},
		{host.ErrInvalidRange, server.CodeInvalidArgument, keyGeneric},
		{host.ErrChanged, server.CodeFailedPrecondition, "error.fileChanged"},
		{fetchfile.ErrHeadChanged, server.CodeFailedPrecondition, "error.fileChangedInCloud"},
		{fetchfile.ErrNotAbsent, server.CodeFailedPrecondition, "error.fileOnDevice"},
		{fetchfile.ErrNoRecord, server.CodeFailedPrecondition, "error.fileNotInCloud"},
		{sessiondomain.ErrNoIdentity, server.CodeFailedPrecondition, "error.noIdentity"},
		{sessiondomain.ErrKeyStore, server.CodeFailedPrecondition, "health.keyStoreFailed"},
		{sessiondomain.ErrSyncNotChosen, server.CodeFailedPrecondition, "error.syncNotChosen"},
		{subscription.ErrBillingUnavailable, server.CodeFailedPrecondition, "error.noSubscriptions"},
		{subscription.ErrNoActiveSubscription, server.CodeFailedPrecondition, keyNoPlan},
		{transfer.ErrWriteNotAllowed, server.CodeFailedPrecondition, keyNoPlan},
		{sessiondomain.ErrAccountDeleted, server.CodeFailedPrecondition, "error.accountDeleted"},
		{sessiondomain.ErrUnauthenticated, server.CodeFailedPrecondition, "error.signInRefused"},
		{sessiondomain.ErrUpdateRequired, server.CodeFailedPrecondition, "error.updateRequired"},
		{sessiondomain.ErrRateLimited, server.CodeUnavailable, "error.serverBusy"},
		{vaultlink.ErrUnsent, server.CodeFailedPrecondition, "error.unsentChanges"},
		{transfer.ErrUnreadable, server.CodeFailedPrecondition, "error.fileNotRead"},
		{vaultlink.ErrNoVault, server.CodeNotFound, "error.noVault"},
		{vaultlink.ErrNoVaults, server.CodeFailedPrecondition, "error.noVaults"},
		{vaultlink.ErrInvalidCatalog, server.CodeFailedPrecondition, "error.invalidCatalog"},
	}, getShareEntries()...)
}

func getShareEntries() []entry {
	return []entry{
		{share.ErrBadCode, server.CodeInvalidArgument, "error.badCode"},
		{share.ErrLinkExpired, server.CodeFailedPrecondition, "error.linkExpired"},
		{share.ErrUnknownShare, server.CodeNotFound, "error.unknownShare"},
		{share.ErrNotConnected, server.CodeFailedPrecondition, "error.vaultNotSynced"},
		{share.ErrReceivedVault, server.CodeFailedPrecondition, "error.receivedVaultNotShared"},
		{share.ErrReceivedNotSynced, server.CodeFailedPrecondition, "error.receivedVaultNotSynced"},
		{share.ErrOwnIdentity, server.CodeFailedPrecondition, "error.ownIdentity"},
		{share.ErrAlreadyReader, server.CodeFailedPrecondition, "error.alreadyReader"},
		{share.ErrChangedIdentity, server.CodeFailedPrecondition, "error.readerIdentityChanged"},
		{share.ErrReaderNotAdded, server.CodeFailedPrecondition, "error.readerNotAdded"},
		{share.ErrNotForThisAccount, server.CodeFailedPrecondition, "error.invitationForAnother"},
		{share.ErrAlreadyReceived, server.CodeFailedPrecondition, "error.shareAlreadyReceived"},
		{share.ErrOwnerChanged, server.CodeFailedPrecondition, "error.ownerIdentityChanged"},
		{share.ErrEnded, server.CodeFailedPrecondition, "health.shareEnded"},
		{share.ErrDamagedLog, server.CodeFailedPrecondition, "error.shareLogDamaged"},
		{share.ErrNotReady, server.CodeFailedPrecondition, "error.shareNotReady"},
		{share.ErrReceivedStop, server.CodeFailedPrecondition, "error.receivedFolderNotStopped"},
		{share.ErrNotReceived, server.CodeFailedPrecondition, "error.folderNotReceived"},
		{share.ErrNotLeft, server.CodeFailedPrecondition, "error.folderNotLeft"},
		{share.ErrUnknownReader, server.CodeFailedPrecondition, "error.unknownReader"},
		{share.ErrNotShared, server.CodeFailedPrecondition, "error.folderNotShared"},
		{share.ErrRolledBack, server.CodeFailedPrecondition, "error.shareWentBack"},
		{share.ErrBadLink, server.CodeFailedPrecondition, "error.badLink"},
		{share.ErrLinkOtherServer, server.CodeFailedPrecondition, "error.linkOtherServer"},
		{share.ErrLinkUsed, server.CodeFailedPrecondition, "accept.used"},
		{share.ErrUnknownRequest, server.CodeFailedPrecondition, "error.unknownRequest"},
		{share.ErrFingerprintNotConfirmed, server.CodeFailedPrecondition, "error.fingerprintNotConfirmed"},
		{share.ErrLinkDeclined, server.CodeFailedPrecondition, "accept.declined"},
		{share.ErrLinkMismatch, server.CodeFailedPrecondition, "error.linkMismatch"},
		{share.ErrApprovalSending, server.CodeFailedPrecondition, "error.invitationSending"},
		{share.ErrShareFull, server.CodeFailedPrecondition, "error.shareFull"},
		{share.ErrShareLogFull, server.CodeFailedPrecondition, "error.shareLogFull"},
		{share.ErrLabelTooLong, server.CodeFailedPrecondition, "error.labelTooLong"},
	}
}

// Failures remembers the last error logged for each operation.
type Failures struct {
	mu   sync.Mutex
	last map[string]string
}

// NewFailures returns an empty Failures.
func NewFailures() *Failures { return &Failures{mu: sync.Mutex{}, last: map[string]string{}} }

func (f *Failures) isNew(operation string, err error) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.last[operation] == err.Error() {
		return false
	}
	f.last[operation] = err.Error()
	return true
}
