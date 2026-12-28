// Package session is the sign-in of this device to the sync server: the identity it signs in with, the
// challenge it signs, and the session the server gives back.
package session

import (
	"errors"
	"fmt"
	"time"
)

var (
	// ErrNoIdentity means this device holds no identity yet.
	ErrNoIdentity = errors.New("no identity on this device")
	// ErrKeyStore means the key store of the machine, the system keychain or the credentials file used without one,
	// refused to read the identity of this device.
	ErrKeyStore = errors.New("the key store failed")
	// ErrCannotOpen means sealed data does not open with the keys of this account.
	ErrCannotOpen = errors.New("the sealed data cannot be opened")
	// ErrSyncNotChosen means the person has not chosen Numen Sync on this device for this identity and server.
	ErrSyncNotChosen = errors.New("the person has not chosen Numen Sync on this device")
	// ErrUpdateRequired means the server needs another protocol version.
	ErrUpdateRequired = errors.New("the sync server needs another version of Numen")
	// ErrUnauthenticated means the server refused the sign-in.
	ErrUnauthenticated = errors.New("the sync server refused the sign-in")
	// ErrUnreachable means the server did not answer.
	ErrUnreachable = errors.New("the sync server could not be reached")
	// ErrInsecureAddress means the server cannot be contacted without sending the session in clear text.
	ErrInsecureAddress = errors.New("the sync server address must be https, or http on this computer")
	// ErrRateLimited means the server refused a call to keep its limits.
	ErrRateLimited = errors.New("the sync server limits the link calls")
	// ErrRevokeBoundaryStale means the server refused a revoke because a log of the account moved past the head the revoke recorded.
	ErrRevokeBoundaryStale = errors.New("the logs of the account moved since the revoke read them")
	// ErrAccountDeleted means the server refused the sign-in because the person deleted the account, from this device or
	// another, and the server has not erased it yet.
	ErrAccountDeleted = errors.New("the account was deleted")
	// ErrNoServer means no sync server address is set.
	ErrNoServer = errors.New("no sync server is set")
)

// DeviceRevokedError means the server refused the sign-in because the account revoked this device. Chain is the chain the
// server stores, which says so.
type DeviceRevokedError struct {
	Chain []byte
	Cause error
}

func (DeviceRevokedError) Error() string { return "this device was revoked" }

func (e DeviceRevokedError) Unwrap() error { return e.Cause }

// RateLimitedError means the server refused a call for now to keep its limits and named how long to wait. It reads as
// ErrRateLimited.
type RateLimitedError struct {
	RetryAfter time.Duration
	Cause      error
}

func (e RateLimitedError) Error() string {
	return fmt.Sprintf("the sync server limits the calls for %s", e.RetryAfter)
}

func (e RateLimitedError) Is(target error) bool { return target == ErrRateLimited }

func (e RateLimitedError) Unwrap() error { return e.Cause }

// IsTerminal reports whether a call that failed with err keeps failing until the next sign-in that succeeds.
func IsTerminal(err error) bool {
	return errors.As(err, new(DeviceRevokedError)) || errors.Is(err, ErrUpdateRequired) || errors.Is(err, ErrNoIdentity) ||
		errors.Is(err, ErrSyncNotChosen) || errors.Is(err, ErrUnauthenticated) || errors.Is(err, ErrAccountDeleted)
}

// Identity is what is public of the identity of this device.
type Identity struct {
	AccountFingerprint string
	DeviceSignKey      []byte
	Chain              []byte
	KeyEpoch           uint32
	ChainLength        uint32
	IsRevoked          bool
	IsBackedUp         bool
}

// Challenge is what the server asks this device to sign: its id, the bytes to sign and its expiry on the clock of
// the server.
type Challenge struct {
	ID        []byte
	Message   []byte
	ExpiresAt time.Time
}

// Proof is what the server checks to give a session.
type Proof struct {
	ChallengeID   []byte
	DeviceSignKey []byte
	Signature     []byte
	Chain         []byte
}

// Session is a session of the server. It lives in memory only and prints as [session], so its token
// reaches no log.
type Session struct {
	Token              string
	ExpiresAt          time.Time
	AccountFingerprint string
}

func (Session) String() string { return "[session]" }

func (s Session) GoString() string { return s.String() }

// ChainStaleError carries the server's chain when the chain presented does not extend it.
type ChainStaleError struct {
	Head  []byte
	Cause error
}

func (e ChainStaleError) Error() string {
	if e.Cause != nil {
		return e.Cause.Error()
	}
	return "the sync server holds a newer chain"
}
func (e ChainStaleError) Unwrap() error { return e.Cause }

// GetBusyText returns what the person reads while Numen waits before it calls again a server that limits the calls.
func GetBusyText(wait time.Duration) string {
	minutes := max(1, int((wait+time.Minute-1)/time.Minute))
	if minutes == 1 {
		return "The sync server is busy. Numen tries again in 1 minute."
	}
	return fmt.Sprintf("The sync server is busy. Numen tries again in %d minutes.", minutes)
}
