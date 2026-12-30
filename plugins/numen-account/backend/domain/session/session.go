// Package session is the sign-in of this device to the account server under Numen Account: the identity it signs in
// with, the challenge it signs, the session the server gives back, and the refusals of the server.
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
	// ErrUpdateRequired means the server needs another protocol version.
	ErrUpdateRequired = errors.New("the account server needs another version of Numen")
	// ErrUnauthenticated means the server refused the sign-in.
	ErrUnauthenticated = errors.New("the account server refused the sign-in")
	// ErrAccountDeleted means the server refused the sign-in because the account was deleted and the person did not choose to open
	// it again.
	ErrAccountDeleted = errors.New("the account was deleted")
	// ErrUnreachable means the server did not answer.
	ErrUnreachable = errors.New("the account server could not be reached")
	// ErrInsecureAddress means the server cannot be contacted without sending the session in clear text.
	ErrInsecureAddress = errors.New("the account server address must be https, or http on this computer")
	// ErrRateLimited means the server refused a call to keep its limits.
	ErrRateLimited = errors.New("the account server limits the calls")
	// ErrRevokeBoundaryStale means the server refused a revoke because a log of the account moved past the head the revoke recorded.
	ErrRevokeBoundaryStale = errors.New("the logs of the account moved since the revoke read them")
	// ErrNoPendingRestore means no restored identity waits to be joined to a chain of its root.
	ErrNoPendingRestore = errors.New("no restore is pending on this device")
	// ErrInvalidChain means the host refused the chain of a join: it does not verify, belongs to another root or is older than the
	// chain mark of the recovery kit.
	ErrInvalidChain = errors.New("the host refused the chain of the account")
	// ErrNoServer means no account server address is set.
	ErrNoServer = errors.New("no account server is set")
	// ErrNoDevice means the chain the server stores lists no such active device.
	ErrNoDevice = errors.New("the account has no such active device")
	// ErrNotChosen means the person did not choose on this device to use the account server for the identity: nothing of the
	// identity goes to the server before that.
	ErrNotChosen = errors.New("the person did not choose to use the account server on this device")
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
	return fmt.Sprintf("the account server limits the calls for %s", e.RetryAfter)
}

func (e RateLimitedError) Is(target error) bool { return target == ErrRateLimited }

func (e RateLimitedError) Unwrap() error { return e.Cause }

// ChainStaleError carries the chain of the server when the chain presented does not extend it.
type ChainStaleError struct {
	Head  []byte
	Cause error
}

func (e ChainStaleError) Error() string {
	if e.Cause != nil {
		return e.Cause.Error()
	}
	return "the account server holds a newer chain"
}

func (e ChainStaleError) Unwrap() error { return e.Cause }

// Identity is what is public of the identity of this device.
type Identity struct {
	AccountFingerprint string
	DeviceSignKey      []byte
	Chain              []byte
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
	IsReopening   bool
}

// Session is a session of the server. It lives in memory only and prints as [session], so its token reaches no log.
type Session struct {
	Token     string
	ExpiresAt time.Time
}

func (Session) String() string { return "[session]" }

func (s Session) GoString() string { return s.String() }

// IsLive reports whether the session lasts beyond margin from now.
func (s Session) IsLive(now time.Time, margin time.Duration) bool {
	return s.Token != "" && now.Add(margin).Before(s.ExpiresAt)
}

// PendingRestore is a restore of recovery words that waits for the account chain of the server.
type PendingRestore struct {
	IsPending     bool
	RootSignKey   []byte
	DeviceSignKey []byte
}

// AccountChain is what the server answers about the account of a root key: its stored chain, or that it has no such account.
// IsDeleted says that the account was deleted.
type AccountChain struct {
	Chain     []byte
	IsFound   bool
	IsDeleted bool
}
