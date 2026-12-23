// Package subscriptionwire answers the methods of the settings view about the subscription of the account.
package subscriptionwire

import (
	"context"
	"errors"
	"math"
	"time"

	"github.com/jiva-studio/numen/plugins/numen-account/backend/api"
	sessiondomain "github.com/jiva-studio/numen/plugins/numen-account/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/domain/subscription"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/ports"
	usecase "github.com/jiva-studio/numen/plugins/numen-account/backend/usecase/subscription"
)

// Subscription answers the methods of the settings view about the subscription of the account.
type Subscription struct {
	identity ports.Identity
	read     *usecase.ReadSubscription
	list     *usecase.ListPlans
	change   *usecase.ChangePlan
	link     *usecase.LinkSubscription
	unlink   *usecase.UnlinkSubscription
}

// UseCases are the use cases the methods of the subscription run.
type UseCases struct {
	Read   *usecase.ReadSubscription
	List   *usecase.ListPlans
	Change *usecase.ChangePlan
	Link   *usecase.LinkSubscription
	Unlink *usecase.UnlinkSubscription
}

// New returns the methods over the identity of the device and the use cases they run.
func New(identity ports.Identity, uses UseCases) *Subscription {
	return &Subscription{
		identity: identity, read: uses.Read, list: uses.List, change: uses.Change, link: uses.Link, unlink: uses.Unlink,
	}
}

// Payments answers the methods of the settings view that open a page of the server where the person pays or manages
// the subscription, and the resumption of a canceled subscription.
type Payments struct {
	identity ports.Identity
	checkout *usecase.CreateCheckout
	portal   *usecase.CreatePortalSession
	resume   *usecase.ResumeSubscription
}

// NewPayments returns the methods over the identity and the use cases they run.
func NewPayments(
	identity ports.Identity, checkout *usecase.CreateCheckout, portal *usecase.CreatePortalSession, resume *usecase.ResumeSubscription,
) *Payments {
	return &Payments{identity: identity, checkout: checkout, portal: portal, resume: resume}
}

// GetSubscription returns the subscription of the account. A device with no identity, or on which the person did not
// choose to use the account server, gets an empty answer and the server is not asked.
func (s *Subscription) GetSubscription(ctx context.Context, _ api.GetSubscriptionRequest) (api.GetSubscriptionResponse, error) {
	none := getNoSubscriptionResponse()
	_, err := s.identity.GetPublicIdentity(ctx)
	if errors.Is(err, sessiondomain.ErrNoIdentity) {
		// gomutants:disable-next-line RETURN_ZERO reason="the response of no subscription is the zero response"
		return none, nil
	}
	if err != nil {
		// gomutants:disable-next-line RETURN_ZERO reason="the response of no subscription is the zero response"
		return none, err
	}
	state, err := s.read.Execute(ctx)
	if errors.Is(err, sessiondomain.ErrNotChosen) {
		none.HasIdentity = true
		return none, nil
	}
	if err != nil {
		// gomutants:disable-next-line RETURN_ZERO reason="the response of no subscription is the zero response"
		return none, err
	}
	return getSubscriptionResponse(state), nil
}

func getNoSubscriptionResponse() api.GetSubscriptionResponse {
	// gomutants:disable-next-line RETURN_ZERO reason="the response of no subscription is the zero response"
	return api.GetSubscriptionResponse{
		HasIdentity: false, IsChosen: false, Phase: "", PeriodEndAt: "", WritesEndAt: "", DeleteAt: "", Plan: "",
		QuotaBytes: 0, UsedBytes: 0, IsCanceled: false, Role: "", Actions: nil, Store: "", IsPaymentFailed: false,
	}
}

func getSubscriptionResponse(state subscription.State) api.GetSubscriptionResponse {
	return api.GetSubscriptionResponse{
		HasIdentity: true, IsChosen: true, Phase: getPhase(state.Phase), PeriodEndAt: formatTime(state.PeriodEnd),
		WritesEndAt: formatTime(state.WritesEnd), DeleteAt: formatTime(state.DeleteAt),
		Plan: state.PlanID, QuotaBytes: state.QuotaBytes, UsedBytes: state.UsedBytes, IsCanceled: state.IsCanceled,
		Role: getRole(state.Role), Actions: getActions(state.Actions), Store: getStore(state.Store), IsPaymentFailed: state.IsPaymentFailed,
	}
}

func getRole(role subscription.Role) api.Role {
	switch role {
	case subscription.RoleOwner:
		return api.RoleOwner
	case subscription.RoleMember:
		return api.RoleMember
	case subscription.RoleNone:
	}
	return ""
}

func getStore(store subscription.Store) api.Store {
	switch store {
	case subscription.StoreWebsite:
		return api.StoreWebsite
	case subscription.StoreGooglePlay:
		return api.StoreGooglePlay
	case subscription.StoreAppStore:
		return api.StoreAppStore
	case subscription.StoreOther:
		return api.StoreOther
	case subscription.StoreNone:
	}
	return ""
}

func getActions(actions []subscription.Action) []api.Action {
	var wire []api.Action
	for _, action := range actions {
		switch action {
		case subscription.ActionChangePlan:
			wire = append(wire, api.ActionChangePlan)
		case subscription.ActionOpenBillingPortal:
			wire = append(wire, api.ActionOpenBillingPortal)
		case subscription.ActionUnlink:
			wire = append(wire, api.ActionUnlink)
		case subscription.ActionResume:
			wire = append(wire, api.ActionResume)
		}
	}
	return wire
}

// ListPlans returns the plans the server sells, ascending by quota and then by period. A device with no identity gets ErrNoIdentity
// and the server is not asked.
func (s *Subscription) ListPlans(ctx context.Context, _ api.ListPlansRequest) (api.ListPlansResponse, error) {
	if _, err := s.identity.GetPublicIdentity(ctx); err != nil {
		// gomutants:disable-next-line RETURN_ZERO reason="a response with no plans is the zero response"
		return api.ListPlansResponse{Plans: nil}, err
	}
	plans, err := s.list.Execute(ctx)
	if err != nil {
		// gomutants:disable-next-line RETURN_ZERO reason="a response with no plans is the zero response"
		return api.ListPlansResponse{Plans: nil}, err
	}
	response := api.ListPlansResponse{Plans: make([]api.Plan, 0, len(plans))}
	for _, plan := range plans {
		response.Plans = append(response.Plans, api.Plan{
			ID: plan.ID, Name: plan.Name, QuotaBytes: plan.QuotaBytes, PriceCents: plan.PriceCents, Currency: plan.Currency,
			Period: getPeriod(plan.Period), IsChargedNow: plan.IsChargedNow, IsRecommended: plan.IsRecommended,
			UsageMultiple: plan.UsageMultiple, StoreProducts: getStoreProducts(plan.StoreProducts),
		})
	}
	return response, nil
}

func getStoreProducts(products []subscription.StoreProduct) []api.StoreProduct {
	var wire []api.StoreProduct
	for _, product := range products {
		wire = append(wire, api.StoreProduct{Store: getStore(product.Store), ProductID: product.ProductID, BasePlanID: product.BasePlanID})
	}
	return wire
}

func getPeriod(period subscription.Period) api.Period {
	if period == subscription.PeriodYear {
		return api.PeriodYear
	}
	return api.PeriodMonth
}

// CreateCheckout returns the address of a payment page for the plan. A device with no identity gets ErrNoIdentity
// and the server is not asked.
func (s *Payments) CreateCheckout(ctx context.Context, request api.CreateCheckoutRequest) (api.CreateCheckoutResponse, error) {
	if _, err := s.identity.GetPublicIdentity(ctx); err != nil {
		return api.CreateCheckoutResponse{CheckoutURL: ""}, err
	}
	address, err := s.checkout.Execute(ctx, request.Plan, request.RequestID)
	return api.CreateCheckoutResponse{CheckoutURL: address}, err
}

// ChangePlan moves the active subscription to the plan and returns the subscription after the change. A device
// with no identity gets ErrNoIdentity and the server is not asked.
func (s *Subscription) ChangePlan(ctx context.Context, request api.ChangePlanRequest) (api.ChangePlanResponse, error) {
	none := api.ChangePlanResponse{Subscription: getNoSubscriptionResponse()}
	if _, err := s.identity.GetPublicIdentity(ctx); err != nil {
		// gomutants:disable-next-line RETURN_ZERO reason="the response of no subscription is the zero response"
		return none, err
	}
	state, err := s.change.Execute(ctx, request.Plan, request.RequestID)
	if err != nil {
		// gomutants:disable-next-line RETURN_ZERO reason="the response of no subscription is the zero response"
		return none, err
	}
	return api.ChangePlanResponse{Subscription: getSubscriptionResponse(state)}, nil
}

func getPhase(phase subscription.Phase) api.Phase {
	switch phase {
	case subscription.PhaseActive:
		return api.PhaseActive
	case subscription.PhaseGrace:
		return api.PhaseGrace
	case subscription.PhaseReadOnly:
		return api.PhaseReadOnly
	case subscription.PhaseDeleted:
		return api.PhaseDeleted
	case subscription.PhaseNone:
	}
	return api.PhaseNone
}

func formatTime(at time.Time) string {
	if at.IsZero() {
		return ""
	}
	return at.UTC().Format(time.RFC3339)
}

// CreatePortalSession returns the address of the page where the person manages the subscription. A device with no
// identity gets ErrNoIdentity and the server is not asked.
func (s *Payments) CreatePortalSession(ctx context.Context, _ api.CreatePortalSessionRequest) (api.CreatePortalSessionResponse, error) {
	if _, err := s.identity.GetPublicIdentity(ctx); err != nil {
		return api.CreatePortalSessionResponse{PortalURL: ""}, err
	}
	address, err := s.portal.Execute(ctx)
	return api.CreatePortalSessionResponse{PortalURL: address}, err
}

// LinkSubscription gives the subscription of the license key to the account and returns the subscription of the account.
// A refusal of the server for the key is an answer with its reason, not an error. A device with no identity gets
// ErrNoIdentity and the server is not asked.
func (s *Subscription) LinkSubscription(ctx context.Context, request api.LinkSubscriptionRequest) (api.LinkSubscriptionResponse, error) {
	none := createLinkResponse(getNoSubscriptionResponse(), "", 0)
	if _, err := s.identity.GetPublicIdentity(ctx); err != nil {
		// gomutants:disable-next-line RETURN_ZERO reason="the response of no subscription is the zero response"
		return none, err
	}
	state, err := s.link.Execute(ctx, request.LicenseKey)
	if err != nil {
		return getLinkRefusal(err)
	}
	return createLinkResponse(getSubscriptionResponse(state), "", 0), nil
}

// UnlinkSubscription releases the subscription the account was given and returns the subscription of the account.
// A device with no identity gets ErrNoIdentity and the server is not asked.
func (s *Subscription) UnlinkSubscription(ctx context.Context, request api.UnlinkSubscriptionRequest) (api.UnlinkSubscriptionResponse, error) {
	none := api.UnlinkSubscriptionResponse{Subscription: getNoSubscriptionResponse()}
	if _, err := s.identity.GetPublicIdentity(ctx); err != nil {
		// gomutants:disable-next-line RETURN_ZERO reason="the response of no subscription is the zero response"
		return none, err
	}
	state, err := s.unlink.Execute(ctx, request.RequestID)
	if err != nil {
		// gomutants:disable-next-line RETURN_ZERO reason="the response of no subscription is the zero response"
		return none, err
	}
	return api.UnlinkSubscriptionResponse{Subscription: getSubscriptionResponse(state)}, nil
}

// ResumeSubscription takes back the cancellation of the subscription and returns the subscription of the account.
// A device with no identity gets ErrNoIdentity and the server is not asked.
func (s *Payments) ResumeSubscription(ctx context.Context, request api.ResumeSubscriptionRequest) (api.ResumeSubscriptionResponse, error) {
	none := api.ResumeSubscriptionResponse{Subscription: getNoSubscriptionResponse()}
	if _, err := s.identity.GetPublicIdentity(ctx); err != nil {
		// gomutants:disable-next-line RETURN_ZERO reason="the response of no subscription is the zero response"
		return none, err
	}
	state, err := s.resume.Execute(ctx, request.RequestID)
	if err != nil {
		// gomutants:disable-next-line RETURN_ZERO reason="the response of no subscription is the zero response"
		return none, err
	}
	return api.ResumeSubscriptionResponse{Subscription: getSubscriptionResponse(state)}, nil
}

func createLinkResponse(state api.GetSubscriptionResponse, refusal api.LinkRefusal, retryAfterSeconds int) api.LinkSubscriptionResponse {
	return api.LinkSubscriptionResponse{Subscription: state, Refusal: refusal, RetryAfterSeconds: retryAfterSeconds}
}

func getLinkRefusal(err error) (api.LinkSubscriptionResponse, error) {
	refused := func(reason api.LinkRefusal) (api.LinkSubscriptionResponse, error) {
		return createLinkResponse(getNoSubscriptionResponse(), reason, 0), nil
	}
	if limited, isLimited := errors.AsType[subscription.KeyRateLimitedError](err); isLimited {
		return createLinkResponse(getNoSubscriptionResponse(), api.LinkRefusalTooManyAttempts, int(math.Ceil(limited.RetryAfter.Seconds()))), nil
	}
	switch {
	case errors.Is(err, subscription.ErrNoSuchKey):
		return refused(api.LinkRefusalNoSuchKey)
	case errors.Is(err, subscription.ErrKeyUsed):
		return refused(api.LinkRefusalKeyUsed)
	case errors.Is(err, subscription.ErrAlreadySubscribed):
		return refused(api.LinkRefusalAlreadySubscribed)
	case errors.Is(err, subscription.ErrPaymentReversed):
		return refused(api.LinkRefusalPaymentReversed)
	case errors.Is(err, subscription.ErrBillingUnavailable):
		return refused(api.LinkRefusalBillingUnavailable)
	}
	// gomutants:disable-next-line RETURN_ZERO reason="the response of no subscription and no refusal is the zero response"
	return createLinkResponse(getNoSubscriptionResponse(), "", 0), err
}
