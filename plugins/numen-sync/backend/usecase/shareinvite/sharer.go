package shareinvite

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/healthkey"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/relay"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	domainshare "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

// HealthKey is the item the plugin reports while a person waits for the sharer to answer.
const HealthKey = "share-request-waiting"

// maxHealthName is the most characters of the device name and of the folder in the text of the item, so that the text fits.
const maxHealthName = 50

// offers is the side of the sharer: the links it made, the requests that come over them and the answers it sends.
type offers struct {
	hub    *Hub
	links  ports.ShareLinks
	relay  ports.Relay
	health ports.Health
	clock  ports.Clock
	random io.Reader
}

func newOffers(deps Deps, hub *Hub) offers {
	return offers{hub: hub, links: deps.Links, relay: deps.Relay, health: deps.Health, clock: deps.Clock, random: deps.Random}
}

func (s offers) add(ctx context.Context, o *offer) error {
	s.hub.mu.Lock()
	s.hub.offers[hex.EncodeToString(o.id)] = o
	s.hub.mu.Unlock()
	return s.hub.add(ctx, func(run context.Context) { s.watch(run, o) })
}

func (s offers) watch(ctx context.Context, o *offer) {
	var after uint32
	backoff := relay.NewBackoff()
	defer s.finish(ctx, o)
	for ctx.Err() == nil && !s.clock.Now().After(o.expiresAt) && !isOfferDone(s.hub, o) {
		answer, err := s.relay.WaitMessages(ctx, o.id, relay.Displayer, after, waitFor)
		if errors.Is(err, relay.ErrChannelGone) {
			return
		}
		if err != nil {
			if s.clock.Wait(ctx, backoff.Next(getNamedWait(err), relay.PickFrom(s.random))) != nil {
				return
			}
			continue
		}
		backoff.Reset()
		for _, one := range answer.Messages {
			after = max(after, one.Seq)
			s.receive(ctx, o, one.Body)
		}
		if answer.IsClosed {
			return
		}
	}
}

func getNamedWait(err error) time.Duration {
	limited, _ := errors.AsType[session.RateLimitedError](err)
	return limited.RetryAfter
}

func isOfferDone(hub *Hub, o *offer) bool {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	return o.isDone
}

func (s offers) finish(ctx context.Context, o *offer) {
	s.hub.mu.Lock()
	o.isDone = true
	o.request = nil
	delete(s.hub.offers, hex.EncodeToString(o.id))
	s.hub.mu.Unlock()
	s.reportWaiting(context.WithoutCancel(ctx))
}

func (s offers) receive(ctx context.Context, o *offer, body []byte) {
	s.hub.mu.Lock()
	channel := o.channel
	s.hub.mu.Unlock()
	if channel == nil {
		s.bind(ctx, o, body)
		return
	}
	plain, err := channel.Open(body)
	if err != nil {
		return
	}
	s.read(ctx, o, plain)
}

func (s offers) bind(ctx context.Context, o *offer, first []byte) {
	reply, channel, err := o.displayer.Accept(first)
	if err != nil {
		return
	}
	if _, err := s.relay.SendMessage(ctx, o.id, relay.Scanner, reply); err != nil {
		return
	}
	s.hub.mu.Lock()
	o.channel = channel
	s.hub.mu.Unlock()
}

func (s offers) read(ctx context.Context, o *offer, plain []byte) {
	m, err := s.links.DecodeLinkMessage(plain)
	if err != nil || m.Kind != domainshare.MessageJoin {
		return
	}
	chain, err := domainshare.ParseReaderCode(domainshare.NewReaderCode(m.Chain))
	if err != nil {
		return
	}
	s.hub.mu.Lock()
	if o.request == nil {
		o.request = &domainshare.LinkRequest{
			Chain: m.Chain, Name: domainshare.CleanDeviceName(m.Name), Fingerprint: chain.Root().Fingerprint().String(),
			Code: o.channel.GetCodeFor(o.owner, chain.Root().Fingerprint().String()),
		}
		o.isRequestBusy = false
	}
	s.hub.mu.Unlock()
	s.reportWaiting(ctx)
}

func (s offers) reportWaiting(ctx context.Context) {
	requests := listRequests(s.hub)
	if len(requests) == 0 {
		if err := s.health.Clear(ctx, HealthKey); err != nil {
			return
		}
		return
	}
	first := requests[0]
	item := health.Item{
		Key: HealthKey, Severity: health.Warning,
		Text:   fmt.Sprintf("%s wants to read %s", healthkey.ShortenName(first.DeviceName, maxHealthName), healthkey.ShortenName(first.Label, maxHealthName)),
		Detail: fmt.Sprintf("Confirmation code %s. Open Numen Sync to allow or decline.", first.Code),
	}
	if err := s.health.Report(ctx, item); err != nil {
		return
	}
}

func listRequests(hub *Hub) []Request {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	var requests []Request
	for key, o := range hub.offers {
		if o.request == nil || o.isDone {
			continue
		}
		requests = append(requests, Request{
			ID: key, VaultID: o.vault, Folder: o.folder, Label: o.getLabel(), DeviceName: o.request.Name, Fingerprint: o.request.Fingerprint, Code: o.request.Code,
		})
	}
	return requests
}

func (o *offer) getLabel() string {
	if o.folder == "" {
		return o.name
	}
	return o.folder
}
