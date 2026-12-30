// Package session is the sign-in of this device for Numen Compute: the identity it signs in with, the challenge
// it signs, the session the sign-in server gives back, and the refusals of the servers.
package session

import (
	"errors"
	"fmt"
	"time"
)

var (
	// ErrNoIdentity means this device holds no identity yet.
	ErrNoIdentity = errors.New("no identity on this device")
	// ErrUnauthenticated means a server refused the sign-in or the session, also for an account that was deleted.
	ErrUnauthenticated = errors.New("the server refused the session of this device")
	// ErrUnreachable means a server did not answer.
	ErrUnreachable = errors.New("the server could not be reached")
	// ErrUpdateRequired means a server needs another protocol version.
	ErrUpdateRequired = errors.New("the server needs another version of Numen")
	// ErrModelNotInPlan means the Compute server refused a chat model the account may not use without a plan.
	ErrModelNotInPlan = errors.New("the model is not in the plan of the account")
	// ErrInsecureAddress means a server address would send the session in clear text.
	ErrInsecureAddress = errors.New("the server address must be https, or http on this computer")
)

// LimitReachedError means the Compute server refused a call until a time: over the monthly limit of the account, or
// with IsFreeUsePaused because the free use of all accounts is spent for the day. Until is zero where the server gave
// no time.
type LimitReachedError struct {
	Until           time.Time
	IsFreeUsePaused bool
}

func (e LimitReachedError) Error() string {
	reason := "the monthly limit is reached"
	if e.IsFreeUsePaused {
		reason = "the free use is paused"
	}
	if e.Until.IsZero() {
		return reason
	}
	return fmt.Sprintf("%s until %s", reason, e.Until.UTC().Format(time.DateOnly))
}

// SignInLimitedError means the sign-in server refused a sign-in over its rate limit for RetryAfter.
type SignInLimitedError struct {
	RetryAfter time.Duration
}

func (e SignInLimitedError) Error() string {
	return fmt.Sprintf("the sign-in server limits the sign-ins for %s", e.RetryAfter)
}

// Addresses are the Compute server and the sign-in server a session is opened for.
type Addresses struct {
	Server       string
	SignInServer string
}

// Identity is what the sign-in needs of the public identity of this device: the account it belongs to, the key of the
// device and the chain.
type Identity struct {
	AccountFingerprint string
	DeviceSignKey      []byte
	Chain              []byte
}

// Challenge is what the sign-in server asks this device to sign: its id, the bytes to sign and its expiry on the
// clock of the server.
type Challenge struct {
	ID        []byte
	Message   []byte
	ExpiresAt time.Time
}

// Proof is what the sign-in server checks to give a session.
type Proof struct {
	ChallengeID   []byte
	DeviceSignKey []byte
	Signature     []byte
	Chain         []byte
	IsReopening   bool
}

// Session is a session of the sign-in server. It lives in memory only and prints as [session], so its token
// reaches no log.
type Session struct {
	Token     string
	ExpiresAt time.Time
}

func (Session) String() string { return "[session]" }

func (s Session) GoString() string { return s.String() }

// IsLive reports whether the session holds a token and lasts longer than margin after now.
func (s Session) IsLive(now time.Time, margin time.Duration) bool {
	return s.Token != "" && now.Add(margin).Before(s.ExpiresAt)
}

// Access is the token of a session with the server addresses it was opened for, so a call sends the token only to the
// server it belongs to. It prints as [session], so its token reaches no log.
type Access struct {
	Token     string
	Addresses Addresses
}

func (Access) String() string { return "[session]" }

func (a Access) GoString() string { return a.String() }
