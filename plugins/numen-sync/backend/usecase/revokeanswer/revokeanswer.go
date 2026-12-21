// Package revokeanswer answers the pending revoke of a device for Numen Sync. Numen Account publishes the revoke once every plugin
// that keeps logs of the account answered it: Sync endorses the heads the revoked device wrote, while this device is still trusted
// to, and gives the core the head of each log that holds an entry of the device. Where Numen Sync is not chosen on this device it
// sends nothing to the sync server and declines.
package revokeanswer

import (
	"bytes"
	"context"
	"time"

	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

const (
	answerInterval   = time.Second
	longestRetryWait = time.Minute
)

// Core is the pending revoke the core keeps, and the answers it takes.
type Core interface {
	GetChainPublish(ctx context.Context) (ports.ChainPublish, error)
	PutRevokeBoundaries(ctx context.Context, device []byte, boundaries []ports.LogPosition) ([]byte, error)
	DeclineRevoke(ctx context.Context, device []byte) ([]byte, error)
}

// Choice reports whether the person chose Numen Sync on this device.
type Choice interface {
	Execute(ctx context.Context) (bool, error)
}

// Endorser signs the heads the revoked devices wrote, so the revoke does not make them unverified.
type Endorser interface {
	Execute(ctx context.Context, revoked [][]byte) error
}

// Boundaries reads the head of each log of the account that holds an entry of the device, verified.
type Boundaries interface {
	Execute(ctx context.Context, device []byte) ([]identity.LogPosition, error)
}

// Deps are what Answer needs.
type Deps struct {
	Core       Core
	Choice     Choice
	Endorse    Endorser
	Boundaries Boundaries
}

// Answer answers the pending revoke the core asks Sync about. The core keeps asking after a decline, so Answer keeps the revoke it
// declined and declines each revoke once; a revoke the core builds again over a newer chain asks anew. Once Sync is chosen it
// sends the boundaries in place of the decline.
type Answer struct {
	deps     Deps
	declined *declinedRevoke
}

// declinedRevoke is the revoke Answer declined: the device and the chain the core holds once it took the decline.
type declinedRevoke struct {
	device []byte
	chain  []byte
}

func (d *declinedRevoke) isOf(pending ports.ChainPublish) bool {
	return d != nil && bytes.Equal(d.device, pending.RevokedDevice) && bytes.Equal(d.chain, pending.Chain)
}

// NewAnswer returns the use case over the dependencies.
func NewAnswer(deps Deps) *Answer { return &Answer{deps: deps, declined: nil} }

// Execute answers the pending revoke when the core waits for the answer of Sync, and returns whether it answered. Where Numen
// Sync is chosen it endorses the heads the device wrote and puts the boundaries of the logs; where it is not, it declines.
func (u *Answer) Execute(ctx context.Context) (bool, error) {
	pending, err := u.deps.Core.GetChainPublish(ctx)
	if err != nil || !pending.IsAnswerDue || len(pending.RevokedDevice) == 0 {
		return false, err
	}
	device := pending.RevokedDevice
	isChosen, err := u.deps.Choice.Execute(ctx)
	if err != nil {
		return false, err
	}
	if !isChosen {
		if u.declined.isOf(pending) {
			return false, nil
		}
		chain, err := u.deps.Core.DeclineRevoke(ctx, device)
		if err != nil {
			return false, err
		}
		u.declined = &declinedRevoke{device: device, chain: chain}
		return true, nil
	}
	if err := u.deps.Endorse.Execute(ctx, [][]byte{device}); err != nil {
		return false, err
	}
	boundaries, err := u.deps.Boundaries.Execute(ctx, device)
	if err != nil {
		return false, err
	}
	positions := make([]ports.LogPosition, 0, len(boundaries))
	for _, boundary := range boundaries {
		positions = append(positions, ports.LogPosition{Log: boundary.Log, Version: boundary.Version, Hash: boundary.Hash})
	}
	if _, err := u.deps.Core.PutRevokeBoundaries(ctx, device, positions); err != nil {
		return false, err
	}
	return true, nil
}

// Loop answers the pending revokes for as long as the plugin runs.
type Loop struct {
	answer *Answer
	clock  ports.Clock
}

// NewLoop returns the loop over the use case and the clock.
func NewLoop(answer *Answer, clock ports.Clock) *Loop { return &Loop{answer: answer, clock: clock} }

// Execute looks for a revoke to answer every second until ctx ends, and returns its error. A failed answer is tried again after a
// wait that doubles up to a minute.
func (u *Loop) Execute(ctx context.Context) error {
	wait := answerInterval
	for {
		if _, err := u.answer.Execute(ctx); err != nil {
			wait = min(2*wait, longestRetryWait)
		} else {
			wait = answerInterval
		}
		if err := u.clock.Wait(ctx, wait); err != nil {
			return err
		}
	}
}
