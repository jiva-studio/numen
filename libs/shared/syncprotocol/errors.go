package syncprotocol

import (
	"errors"
	"fmt"
	"time"

	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
)

var (
	// ErrUpdateRequired means the server needs another protocol version than the client has.
	ErrUpdateRequired = errors.New("the sync server needs another version of Numen")
	// ErrAudienceMismatch means the challenge names another server than the one the client dialed.
	ErrAudienceMismatch = errors.New("the challenge names another server")
	// ErrChallengeOutOfRange means the challenge expires too far from the clock of the client.
	ErrChallengeOutOfRange = errors.New("the challenge expires too far from the clock of this device")
	// ErrMalformedChallenge means the id or the nonce of the challenge has the wrong size.
	ErrMalformedChallenge = errors.New("the challenge is malformed")
	// ErrUploadReservationsFull means unfinished uploads occupy the available reservations.
	ErrUploadReservationsFull = errors.New("too many unfinished uploads")
	// ErrWriteNotAllowed means the server refused a write, for example because the plan of the account has none.
	ErrWriteNotAllowed = errors.New("the sync server does not allow this write")
	// ErrNoVault means the server has no such vault in the account.
	ErrNoVault = errors.New("the sync server has no such vault")
	// ErrVaultExists means the account has a vault with this id already.
	ErrVaultExists = errors.New("the vault exists on the sync server")
	// ErrAlreadySubscribed means the account has an active subscription, so there is nothing to buy.
	ErrAlreadySubscribed = errors.New("the account has an active subscription")
	// ErrBillingUnavailable means the sync server does not sell subscriptions.
	ErrBillingUnavailable = errors.New("the sync server does not sell subscriptions")
	// ErrNoActiveSubscription means a plan change was asked for an account without an active subscription bought by payment.
	ErrNoActiveSubscription = errors.New("the account has no active subscription to change")
	// ErrSamePlan means the account has the plan asked for already.
	ErrSamePlan = errors.New("the account has this plan already")
	// ErrUnknownPlan means the server sells no plan with this id.
	ErrUnknownPlan = errors.New("the sync server sells no such plan")
	// ErrKeyNotFound means the server knows no subscription with this license key.
	ErrKeyNotFound = errors.New("the sync server knows no such license key")
	// ErrKeyUsed means another account uses the license key.
	ErrKeyUsed = errors.New("the license key is used by another account")
	// ErrPaymentReversed means the payment of the subscription of the key was refunded or disputed.
	ErrPaymentReversed = errors.New("the payment of the subscription was refunded")
)

// QuotaExceededError means the account has no room for the bytes asked for.
type QuotaExceededError struct {
	Used  uint64
	Limit uint64
	cause error
}

func (e QuotaExceededError) Error() string {
	return fmt.Sprintf("the sync quota is exceeded: %d of %d bytes used", e.Used, e.Limit)
}

func (e QuotaExceededError) Unwrap() error { return e.cause }

// AccountRestrictedError means the operator restricted the account: it can read and cannot write, whatever its
// subscription says. ReasonCode is the code of the operator for the cause.
type AccountRestrictedError struct {
	Kind       syncv1.AccountRestrictionKind
	ReasonCode string
	cause      error
}

func (e AccountRestrictedError) Error() string {
	return fmt.Sprintf("the sync account is restricted: %s: %s", e.Kind, e.ReasonCode)
}

func (e AccountRestrictedError) Unwrap() error { return e.cause }

// BlobNotReadyError means the blob of a revision of a batch was not uploaded. Index is the position of the
// revision in the batch.
type BlobNotReadyError struct {
	Index uint32
	cause error
}

func (e BlobNotReadyError) Error() string {
	return fmt.Sprintf("the blob of revision %d is not uploaded", e.Index)
}

func (e BlobNotReadyError) Unwrap() error { return e.cause }

// refusalError reads as its sentinel and keeps the Connect error of the server, so connect.CodeOf still answers.
type refusalError struct {
	sentinel error
	cause    error
}

func (r refusalError) Error() string { return r.sentinel.Error() }

func (r refusalError) Unwrap() []error { return []error{r.sentinel, r.cause} }

// ErrBlobMissing means the store of the server no longer holds the body of a blob.
var ErrBlobMissing = errors.New("the sync server lost the body of a file")

// BlobMissingError names the blobs the server lost the bodies of. It reads as ErrBlobMissing and unwraps to the Connect error of the refusal.
type BlobMissingError struct {
	IDs   [][]byte
	cause error
}

func (e BlobMissingError) Error() string { return ErrBlobMissing.Error() }

func (e BlobMissingError) Is(target error) bool { return target == ErrBlobMissing }

func (e BlobMissingError) Unwrap() error { return e.cause }

// MultipartIncompleteError means the parts the storage holds are not the parts the upload needs. Each list holds
// the first 100 part numbers.
type MultipartIncompleteError struct {
	Missing   []uint32
	WrongSize []uint32
	cause     error
}

func (e MultipartIncompleteError) Error() string {
	return fmt.Sprintf("the multipart upload is incomplete: %d parts missing, %d of the wrong size", len(e.Missing), len(e.WrongSize))
}

func (e MultipartIncompleteError) Unwrap() error { return e.cause }

// NewLinkRefusal returns an error that reads as the sentinel and keeps the Connect error of the relay.
func NewLinkRefusal(sentinel error, cause error) error {
	return refusalError{sentinel: sentinel, cause: cause}
}

var (
	// ErrNoShare means the server has no such share root, or the caller was never a member of it.
	ErrNoShare = errors.New("the sync server has no such share")
	// ErrShareExists means a share root with this id exists already.
	ErrShareExists = errors.New("the share exists on the sync server")
	// ErrReaderRefused means the server refused to add a reader. It gives no reason: the same answer covers a root no
	// account has, the owner itself and a member already, so the call does not reveal whether an account has a root key.
	// A full share is ErrShareFull.
	ErrReaderRefused = errors.New("the sync server refused to add the reader")
)

// ShareEndedError means the owner removed the caller from a share, or closed it. Version is the version of the
// entry that did.
type ShareEndedError struct {
	Version uint64
	cause   error
}

func (e ShareEndedError) Error() string {
	return fmt.Sprintf("the share ended at version %d", e.Version)
}

func (e ShareEndedError) Unwrap() error { return e.cause }

var (
	// ErrShareFull means a share has the most active readers the server takes.
	ErrShareFull = errors.New("the share has the most readers")
	// ErrLogFull means the share logs reached a bound of the server.
	ErrLogFull = errors.New("the share log is full")
)

// ShareFullError names the most active readers of one share. It reads as ErrShareFull and unwraps to the Connect
// error of the refusal.
type ShareFullError struct {
	MaxReaders uint32
	cause      error
}

func (e ShareFullError) Error() string {
	return fmt.Sprintf("the share has the most readers (%d)", e.MaxReaders)
}

func (e ShareFullError) Is(target error) bool { return target == ErrShareFull }

func (e ShareFullError) Unwrap() error { return e.cause }

// LogFullError names the bound of the share logs that is reached: share_entries, share_bytes, account_entries or
// account_bytes. It reads as ErrLogFull and unwraps to the Connect error of the refusal.
type LogFullError struct {
	Bound string
	cause error
}

func (e LogFullError) Error() string {
	return fmt.Sprintf("the share log is full (%s)", e.Bound)
}

func (e LogFullError) Is(target error) bool { return target == ErrLogFull }

func (e LogFullError) Unwrap() error { return e.cause }

// RateLimitedError means the server refused a call for now to keep its limits. RetryAfter is how long to wait. It unwraps to the
// Connect error of the refusal.
type RateLimitedError struct {
	RetryAfter time.Duration
	cause      error
}

func (e RateLimitedError) Error() string {
	return fmt.Sprintf("the sync server limits the calls for %s", e.RetryAfter)
}

func (e RateLimitedError) Unwrap() error { return e.cause }

// ErrPageStuck means a page the server sent, with more to come, ends at or before the position it was asked from.
var ErrPageStuck = errors.New("the sync server sent a page that does not move past the position asked")

// ErrTooManyPages means a read of pages went on past MaxPullPages.
var ErrTooManyPages = errors.New("the sync server sent more pages than a read follows")

// CheckPage checks one page of a read that goes on from position to position: with more to come, the next position has
// to be past the one asked from, and the read ends after MaxPullPages pages. Pages count from 1.
func CheckPage(pages int, since, next uint64, hasMore bool) error {
	if !hasMore {
		return nil
	}
	if next <= since {
		return ErrPageStuck
	}
	if pages >= MaxPullPages {
		return ErrTooManyPages
	}
	return nil
}
