package client

import (
	"context"
	"errors"
	"net/http"
	"time"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	accountv1 "github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1/accountv1connect"
)

// SubscriptionClient calls the subscription service of one server with the bearer of the session.
type SubscriptionClient struct {
	rpc    accountv1connect.SubscriptionServiceClient
	server string
}

// NewSubscriptionClient returns the client of the server at address. token returns the session token and is
// read again for each call.
func NewSubscriptionClient(address string, httpClient *http.Client, token func() string) *SubscriptionClient {
	return &SubscriptionClient{rpc: accountv1connect.NewSubscriptionServiceClient(httpClient, address, newClientOptions(address, token)), server: address}
}

// GetSubscription returns the subscription of the account of the session. A response with no phase is an error.
func (c *SubscriptionClient) GetSubscription(ctx context.Context) (accountprotocol.Subscription, error) {
	response, err := c.rpc.GetSubscription(ctx, connect.NewRequest(&accountv1.GetSubscriptionRequest{}))
	if err != nil {
		return accountprotocol.Subscription{}, accountprotocol.ReadSubscriptionError(err)
	}
	return readSubscription(response.Msg)
}

func readSubscription(message *accountv1.GetSubscriptionResponse) (accountprotocol.Subscription, error) {
	if message.GetPhase() == accountv1.SubscriptionPhase_SUBSCRIPTION_PHASE_UNSPECIFIED {
		return accountprotocol.Subscription{}, errors.New("the account server sent a subscription without a phase")
	}
	return accountprotocol.Subscription{
		Phase:           message.GetPhase(),
		Role:            message.GetRole(),
		Actions:         message.GetActions(),
		PeriodEnd:       readUnixTime(message.GetPeriodEndAt()),
		WritesEnd:       readUnixTime(message.GetWritesEndAt()),
		DeleteAt:        readUnixTime(message.GetDeleteAt()),
		PlanID:          message.GetPlan(),
		QuotaBytes:      message.GetQuotaBytes(),
		UsedBytes:       message.GetUsedBytes(),
		IsCanceled:      message.GetIsCanceled(),
		Store:           message.GetStore(),
		IsPaymentFailed: message.GetIsPaymentFailed(),
	}, nil
}

// CreateCheckout returns the address of a payment page for the plan and the account of the session. requestID names
// the action of the person and is the same on every retry of it. An account with an active subscription gets
// ErrAlreadySubscribed. An address that accountprotocol.CheckPaymentAddress refuses is an error: the caller opens it in
// a browser.
func (c *SubscriptionClient) CreateCheckout(ctx context.Context, plan, requestID string) (string, error) {
	if err := accountprotocol.CheckRequestID(requestID); err != nil {
		return "", err
	}
	response, err := c.rpc.CreateCheckout(ctx, connect.NewRequest(&accountv1.CreateCheckoutRequest{Plan: plan, RequestId: requestID}))
	if err != nil {
		return "", accountprotocol.ReadSubscriptionError(err)
	}
	address := response.Msg.GetCheckoutUrl()
	if err := accountprotocol.CheckPaymentAddress(c.server, address); err != nil {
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
func (c *SubscriptionClient) ListPlans(ctx context.Context) ([]accountprotocol.Plan, error) {
	response, err := c.rpc.ListPlans(ctx, connect.NewRequest(&accountv1.ListPlansRequest{}))
	if err != nil {
		return nil, accountprotocol.ReadSubscriptionError(err)
	}
	plans := make([]accountprotocol.Plan, 0, len(response.Msg.GetPlans()))
	for _, plan := range response.Msg.GetPlans() {
		plans = append(plans, accountprotocol.Plan{
			ID: plan.GetId(), Name: plan.GetName(), QuotaBytes: plan.GetQuotaBytes(), PriceCents: plan.GetPriceCents(), Currency: plan.GetCurrency(),
			Period: plan.GetPeriod(), IsChargedNow: plan.IsChargedNow, IsRecommended: plan.GetIsRecommended(),
			UsageMultiple: plan.GetUsageMultiple(), StoreProducts: readStoreProducts(plan.GetStoreProducts()),
		})
	}
	return plans, nil
}

func readStoreProducts(wire []*accountv1.StoreProduct) []accountprotocol.StoreProduct {
	var products []accountprotocol.StoreProduct
	for _, product := range wire {
		products = append(products, accountprotocol.StoreProduct{
			Store: product.GetStore(), ProductID: product.GetProductId(), BasePlanID: product.GetBasePlanId(),
		})
	}
	return products
}

// ChangePlan moves the active subscription of the account of the session to the plan and returns the subscription
// after the change. requestID names the action of the person and is the same on every retry of it. The refusals are
// ErrNoActiveSubscription, ErrSamePlan, ErrUnknownPlan and ErrBillingUnavailable.
func (c *SubscriptionClient) ChangePlan(ctx context.Context, plan, requestID string) (accountprotocol.Subscription, error) {
	if err := accountprotocol.CheckRequestID(requestID); err != nil {
		return accountprotocol.Subscription{}, err
	}
	response, err := c.rpc.ChangePlan(ctx, connect.NewRequest(&accountv1.ChangePlanRequest{Plan: plan, RequestId: requestID}))
	if err != nil {
		return accountprotocol.Subscription{}, accountprotocol.ReadChangePlanError(err)
	}
	return readSubscription(response.Msg.GetSubscription())
}

// CreatePortalSession returns the address of the customer portal of the payment provider. The refusals are ErrNoActiveSubscription for an account that
// never paid by payment, ErrBillingUnavailable and ErrUnreachable when the payment provider fails.
func (c *SubscriptionClient) CreatePortalSession(ctx context.Context) (string, error) {
	response, err := c.rpc.CreatePortalSession(ctx, connect.NewRequest(&accountv1.CreatePortalSessionRequest{}))
	if err != nil {
		return "", accountprotocol.ReadChangePlanError(err)
	}
	address := response.Msg.GetPortalUrl()
	if err := accountprotocol.CheckPaymentAddress(c.server, address); err != nil {
		return "", err
	}
	return address, nil
}

// LinkSubscription gives the subscription of the license key to the account of the session and returns the subscription
// of the account. The refusals are ErrKeyNotFound, ErrKeyUsed, ErrAlreadySubscribed, ErrPaymentReversed,
// RateLimitedError and ErrBillingUnavailable.
func (c *SubscriptionClient) LinkSubscription(ctx context.Context, licenseKey string) (accountprotocol.Subscription, error) {
	response, err := c.rpc.LinkSubscription(ctx, connect.NewRequest(&accountv1.LinkSubscriptionRequest{LicenseKey: licenseKey}))
	if err != nil {
		return accountprotocol.Subscription{}, accountprotocol.ReadLinkError(err)
	}
	return readSubscription(response.Msg.GetSubscription())
}

// UnlinkSubscription releases the member grant and reads the account's resulting subscription. requestID names the
// action of the person and is the same on every retry of it.
func (c *SubscriptionClient) UnlinkSubscription(ctx context.Context, requestID string) (accountprotocol.Subscription, error) {
	if err := accountprotocol.CheckRequestID(requestID); err != nil {
		return accountprotocol.Subscription{}, err
	}
	response, err := c.rpc.UnlinkSubscription(ctx, connect.NewRequest(&accountv1.UnlinkSubscriptionRequest{RequestId: requestID}))
	if err != nil {
		return accountprotocol.Subscription{}, accountprotocol.ReadSubscriptionError(err)
	}
	return readSubscription(response.Msg.GetSubscription())
}

// ResumeSubscription takes back the cancellation of a subscription scheduled to cancel at the end of the period and reads
// the account's resulting subscription. requestID names the action of the person and is the same on every retry of it.
func (c *SubscriptionClient) ResumeSubscription(ctx context.Context, requestID string) (accountprotocol.Subscription, error) {
	if err := accountprotocol.CheckRequestID(requestID); err != nil {
		return accountprotocol.Subscription{}, err
	}
	response, err := c.rpc.ResumeSubscription(ctx, connect.NewRequest(&accountv1.ResumeSubscriptionRequest{RequestId: requestID}))
	if err != nil {
		return accountprotocol.Subscription{}, accountprotocol.ReadResumeError(err)
	}
	return readSubscription(response.Msg.GetSubscription())
}
