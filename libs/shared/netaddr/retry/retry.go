// Package retry is the policy for repeating a call over the network: pauses that grow and are spread by a jitter, and a
// loop over the tries of one call.
package retry

import (
	"context"
	"errors"
	"time"
)

// Clock tells the time and waits. Wait returns the error of the context when the context ends first.
type Clock interface {
	Now() time.Time
	Wait(ctx context.Context, d time.Duration) error
}

// Jitter picks a duration from 0 to the limit, both included.
type Jitter interface {
	Pick(limit time.Duration) time.Duration
}

// Backoff is the pause before the next call after calls that failed in a row. Its limit doubles from First up to
// Longest, and the pause is picked from the upper half of the limit, so that callers that failed together call again apart.
type Backoff struct {
	First   time.Duration
	Longest time.Duration
	limit   time.Duration
}

// Next returns the pause after one more failure in a row, never shorter than named, the wait the server named or zero.
// pick returns a duration from 0 to its limit, both included.
func (b *Backoff) Next(named time.Duration, pick func(limit time.Duration) time.Duration) time.Duration {
	b.limit = min(max(2*b.limit, b.First), b.Longest)
	return PickPause(b.limit, named, pick)
}

// Reset starts the doubling again from First, after a call that succeeded.
func (b *Backoff) Reset() { b.limit = 0 }

// PickPause returns a pause from the upper half of the limit, never shorter than named, the wait the server named or zero.
// pick returns a duration from 0 to its limit, both included.
func PickPause(limit, named time.Duration, pick func(limit time.Duration) time.Duration) time.Duration {
	return max(limit/2+pick(limit-limit/2), named)
}

// Loop repeats a call up to Tries times in all, with the pauses of a Backoff from First to Longest between the tries.
type Loop struct {
	Tries   int
	First   time.Duration
	Longest time.Duration
	Clock   Clock
	Jitter  Jitter
}

// Do runs try until it succeeds and returns its last error. It stops after the last try, once ctx has ended, after a
// failure that readFailure does not call transient, and when the next try would not start before the deadline of ctx and
// before until; a zero until sets no limit. named is the wait the server named, or zero. try must be safe to repeat.
func (l Loop) Do(
	ctx context.Context,
	until time.Time,
	readFailure func(error) (named time.Duration, isTransient bool),
	try func() error,
) error {
	pauses := Backoff{First: l.First, Longest: l.Longest, limit: 0}
	for tries := 1; ; tries++ {
		err := try()
		if err == nil || tries >= l.Tries || ctx.Err() != nil {
			return err
		}
		named, isTransient := readFailure(err)
		if !isTransient {
			return err
		}
		pause := pauses.Next(named, l.Jitter.Pick)
		if !canStartAt(ctx, until, l.Clock.Now().Add(pause)) {
			return err
		}
		if waitErr := l.Clock.Wait(ctx, pause); waitErr != nil {
			return errors.Join(err, waitErr)
		}
	}
}

func canStartAt(ctx context.Context, until, start time.Time) bool {
	if deadline, hasDeadline := ctx.Deadline(); hasDeadline && !start.Before(deadline) {
		return false
	}
	return until.IsZero() || start.Before(until)
}
