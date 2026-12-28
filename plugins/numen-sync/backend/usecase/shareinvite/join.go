package shareinvite

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"io"
	"time"

	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/libs/shared/netaddr/retry"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/relay"
	domainshare "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

// Phase is how a request to read a folder stands, as the person who made it sees it.
type Phase string

const (
	// PhaseConnecting is a request whose first message the sharer did not answer yet.
	PhaseConnecting Phase = "connecting"
	// PhaseWaiting is a request the sharer has to answer; the code is known.
	PhaseWaiting Phase = "waiting"
	// PhaseReceived is a request the sharer approved and whose folder is on this computer.
	PhaseReceived Phase = "received"
	// PhaseDeclined is a request the sharer declined.
	PhaseDeclined Phase = "declined"
	// PhaseUsed is a link another person used before.
	PhaseUsed Phase = "used"
	// PhaseExpired is a request whose link stopped working before the sharer answered.
	PhaseExpired Phase = "expired"
	// PhaseFailed is a request that ended on an error; Status has it.
	PhaseFailed Phase = "failed"
)

// join is the request of this computer to read a folder.
type join struct {
	id          []byte
	invitation  domainshare.LinkInvitation
	scanner     *identity.LinkScanner
	channel     *identity.LinkChannel
	chain       []byte
	account     string
	name        string
	phase       Phase
	code        string
	failure     error
	hasFinished bool
}

// Preview is what a link tells before the person accepts it: the folder, the sharer and the moment the link stops
// working. A shared folder is always read-only for the person.
type Preview struct {
	Folder           string
	OwnerFingerprint string
	ExpiresAt        time.Time
	IsReadOnly       bool
}

// ReadLink reads a link without contacting anybody.
type ReadLink struct {
	links    ports.ShareLinks
	clock    ports.Clock
	isServer func(address string) bool
}

// NewReadLink returns the use case over the dependencies.
func NewReadLink(deps Deps) *ReadLink {
	return &ReadLink{links: deps.Links, clock: deps.Clock, isServer: func(address string) bool { return deps.IsSameAddress(address, deps.Server) }}
}

// Execute refuses a link that is damaged, expired or for another server, and returns what it tells.
func (u *ReadLink) Execute(text string) (Preview, error) {
	invitation, err := checkLink(u.links, text, u.isServer, u.clock.Now())
	if err != nil {
		return Preview{}, err
	}
	return Preview{
		Folder: invitation.Folder, OwnerFingerprint: invitation.Fingerprint, ExpiresAt: invitation.ExpiresAt, IsReadOnly: true,
	}, nil
}

func checkLink(links ports.ShareLinks, text string, isServer func(address string) bool, now time.Time) (domainshare.LinkInvitation, error) {
	invitation, err := links.ParseLink(text)
	if err != nil {
		return domainshare.LinkInvitation{}, err
	}
	if !isServer(invitation.Payload.Server) {
		return domainshare.LinkInvitation{}, domainshare.ErrLinkOtherServer
	}
	if now.After(invitation.ExpiresAt) {
		return domainshare.LinkInvitation{}, domainshare.ErrLinkExpired
	}
	return invitation, nil
}

// JoinRequest is a request that was sent: its id is the one Status takes.
type JoinRequest struct {
	ID               string
	Folder           string
	OwnerFingerprint string
}

// Join asks the sharer of a link to read the folder.
type Join struct {
	hub       *Hub
	links     ports.ShareLinks
	relay     ports.Relay
	clock     ports.Clock
	random    io.Reader
	receiving ports.InvitationReceiver
	warn      func(message string, err error)
	prepare   func(ctx context.Context, text, deviceName string) (*join, []byte, error)
}

// joinStart reads a link and makes the request of this computer for it, with the first message of the handshake.
type joinStart struct {
	links    ports.ShareLinks
	clock    ports.Clock
	identity ports.Identity
	device   ports.Device
	random   io.Reader
	isServer func(address string) bool
	choose   Chooser
}

// NewJoin returns the use case over the dependencies and the hub. It gives warn the error of a request that failed.
func NewJoin(deps Deps, hub *Hub, warn func(message string, err error)) *Join {
	start := joinStart{
		links: deps.Links, clock: deps.Clock, identity: deps.Identity, device: deps.Device, random: deps.Random, choose: deps.Choose,
		isServer: func(address string) bool { return deps.IsSameAddress(address, deps.Server) },
	}
	return &Join{hub: hub, links: deps.Links, relay: deps.Relay, clock: deps.Clock, random: deps.Random, receiving: deps.Receiving, warn: warn, prepare: start.prepare}
}

// Execute checks the link, sends the first message of the handshake and returns; the rest runs in the courier of the
// plugin. A link of this account itself is ErrOwnIdentity. A link it accepts chooses Numen Sync before the sharer is asked.
func (u *Join) Execute(ctx context.Context, text, deviceName string) (JoinRequest, error) {
	mine, first, err := u.prepare(ctx, text, deviceName)
	if err != nil {
		return JoinRequest{}, err
	}
	if _, err := u.relay.SendMessage(ctx, mine.id, relay.Displayer, first); err != nil {
		if errors.Is(err, relay.ErrChannelGone) {
			return JoinRequest{}, domainshare.ErrLinkExpired
		}
		return JoinRequest{}, err
	}
	key := hex.EncodeToString(mine.id)
	u.hub.mu.Lock()
	u.hub.joins[key] = mine
	u.hub.mu.Unlock()
	if err := u.hub.add(ctx, func(run context.Context) { u.watch(run, mine) }); err != nil {
		return JoinRequest{}, err
	}
	return JoinRequest{ID: key, Folder: mine.invitation.Folder, OwnerFingerprint: mine.invitation.Fingerprint}, nil
}

func (s joinStart) prepare(ctx context.Context, text, deviceName string) (*join, []byte, error) {
	invitation, err := checkLink(s.links, text, s.isServer, s.clock.Now())
	if err != nil {
		return nil, nil, err
	}
	own, err := s.identity.GetPublicIdentity(ctx)
	if err != nil {
		return nil, nil, err
	}
	chain, err := identity.ParseChain(own.Chain)
	if err != nil {
		return nil, nil, err
	}
	if chain.Root().Fingerprint().String() == invitation.Fingerprint {
		return nil, nil, domainshare.ErrOwnIdentity
	}
	scanner, first, err := identity.NewLinkScanner(s.random, invitation.Payload)
	if err != nil {
		return nil, nil, domainshare.ErrBadLink
	}
	if s.choose != nil {
		if err := s.choose.Execute(ctx); err != nil {
			return nil, nil, err
		}
	}
	return &join{
		id: bytes.Clone(invitation.Payload.Channel[:]), invitation: invitation, scanner: scanner, channel: nil, chain: own.Chain, account: chain.Root().Fingerprint().String(),
		name: domainshare.CleanDeviceName(s.getDeviceName(deviceName)), phase: PhaseConnecting, code: "", failure: nil, hasFinished: false,
	}, first, nil
}

// Status is how a request stands.
type Status struct {
	Phase            Phase
	Code             string
	Folder           string
	OwnerFingerprint string
	ExpiresAt        time.Time
	Failure          error
}

// GetStatus reads a request of this computer.
type GetStatus struct {
	hub   *Hub
	clock ports.Clock
}

// NewGetStatus returns the use case over the dependencies and the hub.
func NewGetStatus(deps Deps, hub *Hub) *GetStatus { return &GetStatus{hub: hub, clock: deps.Clock} }

// Execute returns the phase of the request; the code shows from PhaseWaiting on. A request that was not answered by the
// time its link expires is PhaseExpired.
func (u *GetStatus) Execute(id string) (Status, error) {
	u.hub.mu.Lock()
	defer u.hub.mu.Unlock()
	mine, isFound := u.hub.joins[id]
	if !isFound {
		return Status{}, domainshare.ErrUnknownRequest
	}
	phase := mine.phase
	if !mine.hasFinished && u.clock.Now().After(mine.invitation.ExpiresAt) {
		phase = PhaseExpired
	}
	return Status{
		Phase: phase, Code: mine.code, Folder: mine.invitation.Folder, OwnerFingerprint: mine.invitation.Fingerprint,
		ExpiresAt: mine.invitation.ExpiresAt, Failure: mine.failure,
	}, nil
}

func (u *Join) watch(ctx context.Context, mine *join) {
	var after uint32
	backoff := relay.NewBackoff()
	for ctx.Err() == nil && !isJoinFinished(u.hub, mine) {
		if u.clock.Now().After(mine.invitation.ExpiresAt) {
			finishJoin(u.hub, mine, PhaseExpired, nil)
			return
		}
		answer, err := u.relay.WaitMessages(ctx, mine.id, relay.Scanner, after, waitFor)
		if err != nil {
			if !u.retry(ctx, mine, err, &backoff) {
				return
			}
			continue
		}
		backoff.Reset()
		for _, one := range answer.Messages {
			after = max(after, one.Seq)
			u.receive(ctx, mine, one.Body)
		}
		if answer.IsClosed {
			finishJoin(u.hub, mine, PhaseExpired, nil)
			return
		}
	}
}

func (u *Join) retry(ctx context.Context, mine *join, failure error, backoff *retry.Backoff) bool {
	switch {
	case errors.Is(failure, relay.ErrChannelGone):
		finishJoin(u.hub, mine, PhaseExpired, nil)
		return false
	case errors.Is(failure, relay.ErrLinkBusy) && mine.channel == nil:
		finishJoin(u.hub, mine, PhaseUsed, domainshare.ErrLinkUsed)
		return false
	}
	return u.clock.Wait(ctx, backoff.Next(getNamedWait(failure), relay.PickFrom(u.random))) == nil
}

func isJoinFinished(hub *Hub, mine *join) bool {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	return mine.hasFinished
}

func finishJoin(hub *Hub, mine *join, phase Phase, failure error) {
	hub.mu.Lock()
	defer hub.mu.Unlock()
	if mine.hasFinished {
		return
	}
	mine.phase, mine.failure, mine.hasFinished = phase, failure, true
}

func (u *Join) receive(ctx context.Context, mine *join, body []byte) {
	if mine.channel == nil {
		u.bind(ctx, mine, body)
		return
	}
	plain, err := mine.channel.Open(body)
	if err != nil {
		return
	}
	m, err := u.links.DecodeLinkMessage(plain)
	if err != nil {
		return
	}
	switch m.Kind {
	case domainshare.MessageApproved:
		u.accept(ctx, mine, m.Invitation)
	case domainshare.MessageDeclined:
		finishJoin(u.hub, mine, PhaseDeclined, domainshare.ErrLinkDeclined)
	}
}

func (u *Join) bind(ctx context.Context, mine *join, body []byte) {
	channel, err := mine.scanner.Accept(body)
	if err != nil {
		return
	}
	request := channel.Seal(u.links.EncodeLinkMessage(domainshare.LinkMessage{Kind: domainshare.MessageJoin, Chain: mine.chain, Name: mine.name, Invitation: ""}))
	if _, err := u.relay.SendMessage(ctx, mine.id, relay.Displayer, request); err != nil {
		return
	}
	u.hub.mu.Lock()
	mine.channel, mine.code, mine.phase = channel, channel.GetCodeFor(mine.invitation.Fingerprint, mine.account), PhaseWaiting
	u.hub.mu.Unlock()
}

func (u *Join) accept(ctx context.Context, mine *join, invitation string) {
	owner, err := u.receiving.GetInvitationOwner(ctx, invitation)
	if err == nil && owner != mine.invitation.Fingerprint {
		err = domainshare.ErrLinkMismatch
	}
	if err == nil {
		err = u.receiving.AcceptInvitation(ctx, invitation)
	}
	if err != nil {
		u.warn("a shared folder could not be received", err)
		finishJoin(u.hub, mine, PhaseFailed, err)
		return
	}
	finishJoin(u.hub, mine, PhaseReceived, nil)
}

func (s joinStart) getDeviceName(given string) string {
	if given != "" {
		return given
	}
	return s.device.GetName()
}
