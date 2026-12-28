// Package linkcourier carries the blobs of a link between the core of this device and the relay of the account server.
package linkcourier

import (
	"bytes"
	"context"
	"errors"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/domain/relay"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/ports"
)

const (
	healthKey       = "link-needs-server"
	healthText      = "Linking needs the account server"
	healthOtherKey  = "link-other-server"
	healthOtherText = "The QR code is for another account server"
	workWait        = 20 * time.Second
	inboundWait     = 10 * time.Second
)

// Chooser records that the person chose on this device to use the account server.
type Chooser interface {
	Execute(ctx context.Context) error
}

// Deps are what the courier needs. Choose is optional: the device that joined the account by a link chooses the account
// server.
type Deps struct {
	Core          ports.LinkCore
	Relay         ports.Relay
	Health        ports.Health
	Clock         ports.Clock
	Jitter        ports.Jitter
	Server        string
	IsSameAddress func(a, b string) bool
	Choose        Chooser
}

// Courier runs for as long as the plugin does.
type Courier struct {
	deps          Deps
	isRaised      bool
	isOtherRaised bool
}

// NewCourier returns the courier over the dependencies.
func NewCourier(deps Deps) *Courier {
	return &Courier{deps: deps, isRaised: false, isOtherRaised: false}
}

// channelState is the channel the courier works on: which side it is, whether it is closed, and the reader of the
// messages of the other side.
type channelState struct {
	id        []byte
	side      relay.Side
	isClosed  bool
	isChosen  bool
	stopWaits context.CancelFunc
	ended     chan struct{}
}

// Execute carries work until ctx ends. The core holds every key and decides when the link ends; the courier posts what
// the core passes on, passes what the other side posts, and closes the channel when the core says the link ended.
func (u *Courier) Execute(ctx context.Context) error {
	var (
		since   uint64
		created []byte
		current channelState
	)
	defer func() { stopWaits(&current) }()
	backoff := relay.NewBackoff()
	for {
		work, err := u.deps.Core.GetLinkWork(ctx, since, workWait)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err == nil && work.Version == since && !work.IsActive {
			continue
		}
		if err == nil {
			err = u.carry(ctx, work, &created, &current)
		}
		if err == nil {
			since = work.Version
			backoff.Reset()
			continue
		}
		if waitErr := u.deps.Clock.Wait(ctx, backoff.Next(getNamedWait(err), u.deps.Jitter.Pick)); waitErr != nil {
			return waitErr
		}
	}
}

func getNamedWait(err error) time.Duration {
	limited, _ := errors.AsType[session.RateLimitedError](err)
	return limited.RetryAfter
}

func stopWaits(current *channelState) {
	if current.stopWaits != nil {
		current.stopWaits()
		<-current.ended
	}
}

func (u *Courier) carry(ctx context.Context, work ports.LinkWork, created *[]byte, current *channelState) error {
	if work.Server != "" && !u.deps.IsSameAddress(work.Server, u.deps.Server) {
		u.reportOtherServer(ctx)
		return nil
	}
	if work.WantsChannel && len(work.ChannelID) == 0 {
		return u.makeChannel(ctx, created)
	}
	if len(work.ChannelID) == 0 {
		return nil
	}
	if !bytes.Equal(current.id, work.ChannelID) {
		stopWaits(current)
		*current = channelState{id: bytes.Clone(work.ChannelID), side: getSide(work.ChannelID, *created), isClosed: false, isChosen: false, stopWaits: nil, ended: nil}
	}
	if err := u.sendBlobs(ctx, current, work.Outbound); err != nil {
		return err
	}
	if work.IsJoined {
		if err := u.choose(ctx, current); err != nil {
			return err
		}
	}
	if work.IsClosed {
		return u.close(ctx, current)
	}
	u.startWaits(ctx, current)
	return nil
}

func (u *Courier) choose(ctx context.Context, current *channelState) error {
	if current.isChosen || u.deps.Choose == nil {
		return nil
	}
	if err := u.deps.Choose.Execute(ctx); err != nil {
		return err
	}
	current.isChosen = true
	return nil
}

func getSide(id, created []byte) relay.Side {
	if bytes.Equal(id, created) {
		return relay.Displayer
	}
	return relay.Scanner
}

func getOtherSide(side relay.Side) relay.Side {
	if side == relay.Displayer {
		return relay.Scanner
	}
	return relay.Displayer
}

func (u *Courier) makeChannel(ctx context.Context, created *[]byte) error {
	channel, err := u.deps.Relay.CreateChannel(ctx)
	if err != nil {
		u.report(ctx)
		return err
	}
	if err := u.deps.Core.SetLinkChannel(ctx, channel.ID); err != nil {
		return err
	}
	*created = bytes.Clone(channel.ID)
	u.clear(ctx)
	return nil
}

func (u *Courier) sendBlobs(ctx context.Context, current *channelState, blobs [][]byte) error {
	for _, blob := range blobs {
		_, err := u.deps.Relay.SendMessage(ctx, current.id, getOtherSide(current.side), blob)
		if errors.Is(err, relay.ErrChannelGone) {
			return nil
		}
		if err != nil {
			u.report(ctx)
			return err
		}
	}
	return nil
}

func (u *Courier) close(ctx context.Context, current *channelState) error {
	stopWaits(current)
	if current.isClosed {
		return nil
	}
	err := u.deps.Relay.CloseChannel(ctx, current.id)
	if err != nil && !errors.Is(err, relay.ErrChannelGone) {
		u.report(ctx)
		return err
	}
	current.isClosed = true
	return nil
}

func (u *Courier) startWaits(ctx context.Context, current *channelState) {
	if current.stopWaits != nil || current.isClosed {
		return
	}
	waitCtx, stop := context.WithCancel(ctx)
	ended := make(chan struct{})
	current.stopWaits, current.ended = stop, ended
	id, side := bytes.Clone(current.id), current.side
	go func() {
		defer close(ended)
		u.readInbound(waitCtx, id, side)
	}()
}

func (u *Courier) readInbound(ctx context.Context, id []byte, side relay.Side) {
	var after uint32
	backoff := relay.NewBackoff()
	for ctx.Err() == nil {
		answer, err := u.deps.Relay.WaitMessages(ctx, id, side, after, inboundWait)
		if errors.Is(err, relay.ErrChannelGone) {
			return
		}
		if err != nil {
			if u.deps.Clock.Wait(ctx, backoff.Next(getNamedWait(err), u.deps.Jitter.Pick)) != nil {
				return
			}
			continue
		}
		backoff.Reset()
		for _, message := range answer.Messages {
			after = max(after, message.Seq)
			if err := u.deps.Core.PutLinkInbound(ctx, message.Body); err != nil {
				return
			}
		}
		if answer.IsClosed {
			return
		}
	}
}

func (u *Courier) report(ctx context.Context) {
	item := health.Item{Key: healthKey, Severity: health.Warning, Text: healthText}
	if u.deps.Health.Report(ctx, item) == nil {
		u.isRaised = true
	}
}

func (u *Courier) reportOtherServer(ctx context.Context) {
	if u.isOtherRaised {
		return
	}
	item := health.Item{
		Key: healthOtherKey, Severity: health.Warning, Text: healthOtherText,
		Detail: "Numen does not send a link to any server but the one this device is set to.",
	}
	if u.deps.Health.Report(ctx, item) == nil {
		u.isOtherRaised = true
	}
}

func (u *Courier) clear(ctx context.Context) {
	if u.isRaised && u.deps.Health.Clear(ctx, healthKey) == nil {
		u.isRaised = false
	}
}
