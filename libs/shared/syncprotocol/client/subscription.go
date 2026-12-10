package client

import (
	"context"
	"errors"
	"net/http"
	"time"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1/syncv1connect"
)

// SubscriptionClient calls the subscription service of one server with the bearer of the session.
type SubscriptionClient struct {
	rpc    syncv1connect.SubscriptionServiceClient
	server string
}

// NewSubscriptionClient returns the client of the server at address. token returns the session token and is
// read again for each call.
func NewSubscriptionClient(address string, httpClient *http.Client, token func() string) *SubscriptionClient {
	return &SubscriptionClient{rpc: syncv1connect.NewSubscriptionServiceClient(httpClient, address, newClientOptions(address, token)), server: address}
}

// GetSubscription returns the subscription of the account of the session. A response with no phase is an error.
func (c *SubscriptionClient) GetSubscription(ctx context.Context) (syncprotocol.Subscription, error) {
	response, err := c.rpc.GetSubscription(ctx, connect.NewRequest(&syncv1.GetSubscriptionRequest{}))
	if err != nil {
		return syncprotocol.Subscription{}, syncprotocol.ReadSubscriptionError(err)
	}
	return readSubscription(response.Msg)
}

func readSubscription(message *syncv1.GetSubscriptionResponse) (syncprotocol.Subscription, error) {
	if message.GetPhase() == syncv1.SubscriptionPhase_SUBSCRIPTION_PHASE_UNSPECIFIED {
		return syncprotocol.Subscription{}, errors.New("the sync server sent a subscription without a phase")
	}
	return syncprotocol.Subscription{
		Phase:      message.GetPhase(),
		Role:       message.GetRole(),
		Actions:    message.GetActions(),
		PeriodEnd:  readUnixTime(message.GetPeriodEndAt()),
		WritesEnd:  readUnixTime(message.GetWritesEndAt()),
		DeleteAt:   readUnixTime(message.GetDeleteAt()),
		PlanID:     message.GetPlan(),
		QuotaBytes: message.GetQuotaBytes(),
		UsedBytes:  message.GetUsedBytes(),
		IsTrial:    message.GetIsTrial(),
		IsCanceled: message.GetIsCanceled(),
	}, nil
}

// CreateCheckout returns the address of a payment page for the plan and the account of the session. requestID names
// the action of the person and is the same on every retry of it. An account with an active subscription gets
// ErrAlreadySubscribed. An address that syncprotocol.CheckPaymentAddress refuses is an error: the caller opens it in
// a browser.
func (c *SubscriptionClient) CreateCheckout(ctx context.Context, plan, requestID string) (string, error) {
	if err := syncprotocol.CheckRequestID(requestID); err != nil {
		return "", err
	}
	response, err := c.rpc.CreateCheckout(ctx, connect.NewRequest(&syncv1.CreateCheckoutRequest{Plan: plan, RequestId: requestID}))
	if err != nil {
		return "", syncprotocol.ReadSubscriptionError(err)
	}
	address := response.Msg.GetCheckoutUrl()
	if err := syncprotocol.CheckPaymentAddress(c.server, address); err != nil {
		return "", err
	}
	return address, nil
}

func readUnixTime(seconds int64) time.Time {
	if seconds == 0 {
		return time.Time{}
	}
	return time.Unix(seconds, 0)
}

// ListPlans returns the plans the server sells, ascending by quota and then by period. A server that sells none is
// ErrBillingUnavailable.
func (c *SubscriptionClient) ListPlans(ctx context.Context) ([]syncprotocol.Plan, error) {
	response, err := c.rpc.ListPlans(ctx, connect.NewRequest(&syncv1.ListPlansRequest{}))
	if err != nil {
		return nil, syncprotocol.ReadSubscriptionError(err)
	}
	plans := make([]syncprotocol.Plan, 0, len(response.Msg.GetPlans()))
	for _, plan := range response.Msg.GetPlans() {
		plans = append(plans, syncprotocol.Plan{
			ID: plan.GetId(), Name: plan.GetName(), QuotaBytes: plan.GetQuotaBytes(), PriceCents: plan.GetPriceCents(), Currency: plan.GetCurrency(),
			Period: plan.GetPeriod(), IsChargedNow: plan.IsChargedNow,
		})
	}
	return plans, nil
}

// ChangePlan moves the active subscription of the account of the session to the plan and returns the subscription
// after the change. requestID names the action of the person and is the same on every retry of it. The refusals are
// ErrNoActiveSubscription, ErrSamePlan, ErrUnknownPlan and ErrBillingUnavailable.
func (c *SubscriptionClient) ChangePlan(ctx context.Context, plan, requestID string) (syncprotocol.Subscription, error) {
	if err := syncprotocol.CheckRequestID(requestID); err != nil {
		return syncprotocol.Subscription{}, err
	}
	response, err := c.rpc.ChangePlan(ctx, connect.NewRequest(&syncv1.ChangePlanRequest{Plan: plan, RequestId: requestID}))
	if err != nil {
		return syncprotocol.Subscription{}, syncprotocol.ReadChangePlanError(err)
	}
	return readSubscription(response.Msg.GetSubscription())
}

// CreatePortalSession returns the address of the customer portal of the payment provider. The refusals are ErrNoActiveSubscription for an account that
// never paid by payment, ErrBillingUnavailable and ErrUnreachable when the payment provider fails.
func (c *SubscriptionClient) CreatePortalSession(ctx context.Context) (string, error) {
	response, err := c.rpc.CreatePortalSession(ctx, connect.NewRequest(&syncv1.CreatePortalSessionRequest{}))
	if err != nil {
		return "", syncprotocol.ReadChangePlanError(err)
	}
	address := response.Msg.GetPortalUrl()
	if err := syncprotocol.CheckPaymentAddress(c.server, address); err != nil {
		return "", err
	}
	return address, nil
}

// LinkSubscription gives the subscription of the license key to the account of the session and returns the subscription
// of the account. The refusals are ErrKeyNotFound, ErrKeyUsed, ErrAlreadySubscribed, ErrPaymentReversed,
// RateLimitedError and ErrBillingUnavailable.
func (c *SubscriptionClient) LinkSubscription(ctx context.Context, licenseKey string) (syncprotocol.Subscription, error) {
	response, err := c.rpc.LinkSubscription(ctx, connect.NewRequest(&syncv1.LinkSubscriptionRequest{LicenseKey: licenseKey}))
	if err != nil {
		return syncprotocol.Subscription{}, syncprotocol.ReadLinkError(err)
	}
	return readSubscription(response.Msg.GetSubscription())
}

// UnlinkSubscription releases the member grant and reads the account's resulting subscription. requestID names the
// action of the person and is the same on every retry of it.
func (c *SubscriptionClient) UnlinkSubscription(ctx context.Context, requestID string) (syncprotocol.Subscription, error) {
	if err := syncprotocol.CheckRequestID(requestID); err != nil {
		return syncprotocol.Subscription{}, err
	}
	response, err := c.rpc.UnlinkSubscription(ctx, connect.NewRequest(&syncv1.UnlinkSubscriptionRequest{RequestId: requestID}))
	if err != nil {
		return syncprotocol.Subscription{}, syncprotocol.ReadSubscriptionError(err)
	}
	return readSubscription(response.Msg.GetSubscription())
}

// ResumeSubscription takes back the cancellation of a subscription scheduled to cancel at the end of the period and reads
// the account's resulting subscription. requestID names the action of the person and is the same on every retry of it.
func (c *SubscriptionClient) ResumeSubscription(ctx context.Context, requestID string) (syncprotocol.Subscription, error) {
	if err := syncprotocol.CheckRequestID(requestID); err != nil {
		return syncprotocol.Subscription{}, err
	}
	response, err := c.rpc.ResumeSubscription(ctx, connect.NewRequest(&syncv1.ResumeSubscriptionRequest{RequestId: requestID}))
	if err != nil {
		return syncprotocol.Subscription{}, syncprotocol.ReadResumeError(err)
	}
	return readSubscription(response.Msg.GetSubscription())
}
