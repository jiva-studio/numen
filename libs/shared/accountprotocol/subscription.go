package accountprotocol

import (
	"time"

	accountv1 "github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1"
)

// SubscriptionPhase is the phase of a subscription as the server tells it.
type SubscriptionPhase = accountv1.SubscriptionPhase

// BillingPeriod is how often a plan bills, as the server tells it.
type BillingPeriod = accountv1.BillingPeriod

// Plan is a plan the server sells: its id, its name, how many bytes it holds, its price for one period in cents
// of the currency, tax included, and that period. The price is information; the payment page holds the one that is
// charged. UsageMultiple is its usage as a multiple of the smallest plan, 0 when the server does not tell it. StoreProducts
// are the products of the app stores that sell the plan, nil when the server sent none.
type Plan struct {
	IsChargedNow  *bool
	ID            string
	Name          string
	QuotaBytes    uint64
	PriceCents    uint64
	Currency      string
	Period        BillingPeriod
	IsRecommended bool
	UsageMultiple uint32
	StoreProducts []StoreProduct
}

// StoreProduct names a plan in an app store. BasePlanID is empty for a store without base plans.
type StoreProduct struct {
	Store      accountv1.SubscriptionStore
	ProductID  string
	BasePlanID string
}

// Subscription is the subscription of an account. A time the server did not send is the zero time. PlanID is empty
// and QuotaBytes is 0 while the phase is none. UsedBytes may be above QuotaBytes after a change to a smaller plan. IsCanceled
// is true while the subscription does not renew; it keeps its phase until PeriodEnd. Store is unspecified
// when the server sent none. IsPaymentFailed is true while the store may still charge a payment that failed.
type Subscription struct {
	Role            accountv1.SubscriptionRole
	Actions         []accountv1.SubscriptionAction
	Phase           SubscriptionPhase
	PeriodEnd       time.Time
	WritesEnd       time.Time
	DeleteAt        time.Time
	PlanID          string
	QuotaBytes      uint64
	UsedBytes       uint64
	IsCanceled      bool
	Store           accountv1.SubscriptionStore
	IsPaymentFailed bool
}
