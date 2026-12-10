package shareinvite

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/relay"
	domainshare "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

const fingerprintTag = 6

// ListRequests lists the people who wait for the sharer to answer.
type ListRequests struct{ hub *Hub }

// NewListRequests returns the use case over the hub.
func NewListRequests(hub *Hub) *ListRequests { return &ListRequests{hub: hub} }

// Execute returns the requests, the oldest id first.
func (u *ListRequests) Execute(_ context.Context) []Request {
	requests := listRequests(u.hub)
	slices.SortFunc(requests, func(a, b Request) int { return strings.Compare(a.ID, b.ID) })
	return requests
}

// Invitation is a link that works still: whether a person joined it, and when it stops working.
type Invitation struct {
	ID          string
	Folder      string
	ExpiresAt   time.Time
	IsRequested bool
}

// ListInvitations lists the links of the sharer that work still.
type ListInvitations struct{ hub *Hub }

// NewListInvitations returns the use case over the hub.
func NewListInvitations(hub *Hub) *ListInvitations { return &ListInvitations{hub: hub} }

// Execute returns the links that were not used up, revoked or expired, the oldest id first.
func (u *ListInvitations) Execute(_ context.Context) []Invitation {
	hub := u.hub
	hub.mu.Lock()
	var listed []Invitation
	for key, o := range hub.offers {
		if !o.isDone {
			listed = append(listed, Invitation{ID: key, Folder: o.folder, ExpiresAt: o.expiresAt, IsRequested: o.request != nil})
		}
	}
	hub.mu.Unlock()
	slices.SortFunc(listed, func(a, b Invitation) int { return strings.Compare(a.ID, b.ID) })
	return listed
}

func (s offers) claim(id string) (*offer, *domainshare.LinkRequest, error) {
	s.hub.mu.Lock()
	defer s.hub.mu.Unlock()
	o, isFound := s.hub.offers[id]
	if !isFound || o.isDone || o.request == nil || o.isRequestBusy {
		return nil, nil, domainshare.ErrUnknownRequest
	}
	if s.clock.Now().After(o.expiresAt) {
		return nil, nil, domainshare.ErrLinkExpired
	}
	o.isRequestBusy = true
	return o, o.request, nil
}

func release(hub *Hub, o *offer) {
	hub.mu.Lock()
	o.isRequestBusy = false
	hub.mu.Unlock()
}

func end(hub *Hub, o *offer) {
	hub.mu.Lock()
	o.isDone = true
	hub.mu.Unlock()
}

func (s offers) seal(o *offer, m domainshare.LinkMessage) []byte {
	s.hub.mu.Lock()
	defer s.hub.mu.Unlock()
	return o.channel.Seal(s.links.EncodeLinkMessage(m))
}

// sealApproval seals the approval once and returns the same bytes to every send of it: each seal takes the next counter
// of the channel, and the person opens only the next one, so a resealed approval after a failed send is never opened.
func (s offers) sealApproval(o *offer, invited string) []byte {
	s.hub.mu.Lock()
	defer s.hub.mu.Unlock()
	if o.approval == nil {
		o.approval = o.channel.Seal(s.links.EncodeLinkMessage(domainshare.LinkMessage{Kind: domainshare.MessageApproved, Chain: nil, Name: "", Invitation: invited}))
	}
	return o.approval
}

func (s offers) sendAnswer(ctx context.Context, o *offer, sealed []byte) error {
	if _, err := s.relay.SendMessage(ctx, o.id, relay.Scanner, sealed); err != nil {
		return err
	}
	if err := s.closeChannel(ctx, o.id); err != nil {
		queueCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), retryAfter)
		defer cancel()
		select {
		case s.hub.tasks <- func(run context.Context) { s.retryCloseChannel(run, o) }:
		case <-queueCtx.Done():
		}
	}
	return nil
}

func (s offers) retryCloseChannel(ctx context.Context, o *offer) {
	for _, delay := range []time.Duration{retryAfter, 2 * retryAfter, 4 * retryAfter} {
		if s.clock.Wait(ctx, delay) != nil || s.closeChannel(ctx, o.id) == nil {
			return
		}
	}
}

func (s offers) closeChannel(ctx context.Context, id []byte) error {
	err := s.relay.CloseChannel(ctx, id)
	if errors.Is(err, relay.ErrChannelGone) {
		return nil
	}
	return err
}

// Approve lets a person read a folder.
type Approve struct {
	offers  offers
	sharing ports.FolderSharer
}

// NewApprove returns the use case over the dependencies and the hub.
func NewApprove(deps Deps, hub *Hub) *Approve {
	return &Approve{offers: newOffers(deps, hub), sharing: deps.Sharing}
}

// Execute shares the folder if it is not shared yet, adds the person as a reader, and sends the person the invitation
// over the channel of the link. The link is used up once the invitation is sent. The fingerprint is the one the sharer confirmed with the person and must be the
// fingerprint of the request (ErrFingerprintNotConfirmed otherwise, and the request stays to answer). A failure leaves the request to answer
// again, and a failed send is retried until the link expires; the person is added as a reader once. A request after its
// link expired is ErrLinkExpired.
func (u *Approve) Execute(ctx context.Context, id, fingerprint string) error {
	o, p, err := u.offers.claim(id)
	if err != nil {
		return err
	}
	if !isSameFingerprint(fingerprint, p.Fingerprint) {
		release(u.offers.hub, o)
		return domainshare.ErrFingerprintNotConfirmed
	}
	invited, err := u.getInvitation(ctx, o, p)
	if err != nil {
		release(u.offers.hub, o)
		return err
	}
	if err := u.deliver(ctx, o, invited); err != nil {
		queueCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), retryAfter)
		defer cancel()
		select {
		case u.offers.hub.tasks <- func(run context.Context) { u.retryDelivery(run, o, invited) }:
		case <-queueCtx.Done():
		}
		return err
	}
	return nil
}

func (u *Approve) getInvitation(ctx context.Context, o *offer, p *domainshare.LinkRequest) (string, error) {
	u.offers.hub.mu.Lock()
	invited := o.invitation
	u.offers.hub.mu.Unlock()
	if invited != "" {
		return invited, nil
	}
	invited, err := u.addReader(ctx, o, p)
	if err != nil {
		return "", err
	}
	u.offers.hub.mu.Lock()
	o.invitation = invited
	u.offers.hub.mu.Unlock()
	return invited, nil
}

func (u *Approve) deliver(ctx context.Context, o *offer, invited string) error {
	err := u.offers.sendAnswer(ctx, o, u.offers.sealApproval(o, invited))
	if err != nil {
		release(u.offers.hub, o)
		return err
	}
	end(u.offers.hub, o)
	u.offers.reportWaiting(ctx)
	return nil
}

func (u *Approve) retryDelivery(ctx context.Context, o *offer, invited string) {
	for delay := retryAfter; ; delay = min(2*delay, maxDeliveryWait) {
		if u.offers.clock.Wait(ctx, delay) != nil {
			return
		}
		if !u.claimForDelivery(o) {
			if isOfferDone(u.offers.hub, o) || u.offers.clock.Now().After(o.expiresAt) {
				return
			}
			continue
		}
		if u.deliver(ctx, o, invited) == nil {
			return
		}
	}
}

func (u *Approve) claimForDelivery(o *offer) bool {
	hub := u.offers.hub
	hub.mu.Lock()
	defer hub.mu.Unlock()
	if o.isDone || o.isRequestBusy || o.request == nil || u.offers.clock.Now().After(o.expiresAt) {
		return false
	}
	o.isRequestBusy = true
	return true
}

func (u *Approve) addReader(ctx context.Context, o *offer, p *domainshare.LinkRequest) (string, error) {
	code := domainshare.NewReaderCode(p.Chain)
	invited, err := u.sharing.ShareWithReader(ctx, o.vault, o.folder, code, p.Name)
	if errors.Is(err, domainshare.ErrChangedIdentity) {
		label := p.Name + " (" + p.Fingerprint[:min(fingerprintTag, len(p.Fingerprint))] + ")"
		invited, err = u.sharing.ShareWithReader(ctx, o.vault, o.folder, code, label)
	}
	return invited, err
}

// Decline refuses a person.
type Decline struct{ offers offers }

// NewDecline returns the use case over the dependencies and the hub.
func NewDecline(deps Deps, hub *Hub) *Decline { return &Decline{offers: newOffers(deps, hub)} }

// Execute tells the person over the channel that the request was declined and uses the link up.
func (u *Decline) Execute(ctx context.Context, id string) error {
	o, _, err := u.offers.claim(id)
	if err != nil {
		return err
	}
	end(u.offers.hub, o)
	u.offers.reportWaiting(ctx)
	err = u.offers.sendAnswer(ctx, o, u.offers.seal(o, domainshare.LinkMessage{Kind: domainshare.MessageDeclined, Chain: nil, Name: "", Invitation: ""}))
	release(u.offers.hub, o)
	return err
}

// Revoke makes a link stop working.
type Revoke struct{ offers offers }

// NewRevoke returns the use case over the dependencies and the hub.
func NewRevoke(deps Deps, hub *Hub) *Revoke { return &Revoke{offers: newOffers(deps, hub)} }

// Execute closes the channel of a link that was not used up, and drops a request that waits on it.
func (u *Revoke) Execute(ctx context.Context, id string) error {
	hub := u.offers.hub
	hub.mu.Lock()
	o, isFound := hub.offers[id]
	if !isFound || o.isDone {
		hub.mu.Unlock()
		return domainshare.ErrUnknownRequest
	}
	o.isDone = true
	hub.mu.Unlock()
	u.offers.reportWaiting(ctx)
	return u.offers.closeChannel(ctx, o.id)
}

func isSameFingerprint(confirmed, wanted string) bool {
	return confirmed != "" && strings.EqualFold(strings.Join(strings.Fields(confirmed), " "), strings.Join(strings.Fields(wanted), " "))
}
