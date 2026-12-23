// Package subscription is the subscription of the account as the account server tells it. The server decides the
// phase and the times; nothing here computes a date.
package subscription

import "time"

// Phase is where the subscription stands.
type Phase int

const (
	// PhaseNone is an account that never had a subscription.
	PhaseNone Phase = iota + 1
	// PhaseActive is a paid period that runs.
	PhaseActive
	// PhaseGrace is a period that ended and whose changes are still sent until WritesEnd.
	PhaseGrace
	// PhaseReadOnly is an account whose changes the server refuses and whose vaults it deletes at DeleteAt.
	PhaseReadOnly
	// PhaseDeleted is an account whose vaults the server deleted.
	PhaseDeleted
)

// Role is what the account is to the subscription: its purchaser or a member it was given to.
type Role int

const (
	// RoleNone is a role the server did not send or this version does not know.
	RoleNone Role = iota
	// RoleOwner is the account that purchased the subscription.
	RoleOwner
	// RoleMember is an account the subscription was linked to.
	RoleMember
)

// Action is an operation on the subscription that the server allows the account.
type Action int

const (
	// ActionChangePlan moves the subscription to another plan.
	ActionChangePlan Action = iota + 1
	// ActionOpenBillingPortal opens the page where the subscription is managed.
	ActionOpenBillingPortal
	// ActionUnlink releases the subscription the account was given.
	ActionUnlink
	// ActionResume takes back the cancellation of a subscription that does not renew.
	ActionResume
)

// Store is where the subscription was bought and where the person manages it.
type Store int

const (
	// StoreNone is a store the server did not send.
	StoreNone Store = iota
	// StoreWebsite is a payment page of the seller, or a license key bought there.
	StoreWebsite
	StoreGooglePlay
	StoreAppStore
	// StoreOther is a store this version does not know.
	StoreOther
)

// State is the subscription with its times. A time the server did not send is the zero time. PlanID is empty while
// the phase is none, and UsedBytes may be above QuotaBytes. IsCanceled is true while the subscription does not renew; it keeps its phase until
// PeriodEnd. Role is RoleNone and Actions is empty when the server sent none; the server alone decides what an account may do.
// Store is StoreNone when the server sent none. IsPaymentFailed is true while the store may still charge a payment that failed.
type State struct {
	Role            Role
	Actions         []Action
	Phase           Phase
	PeriodEnd       time.Time
	WritesEnd       time.Time
	DeleteAt        time.Time
	PlanID          string
	QuotaBytes      uint64
	UsedBytes       uint64
	IsCanceled      bool
	Store           Store
	IsPaymentFailed bool
}

// Period is how often a plan bills.
type Period int

const (
	// PeriodMonth is a plan that bills every month.
	PeriodMonth Period = iota + 1
	// PeriodYear is a plan that bills every year.
	PeriodYear
)

// Plan is a plan the server sells. PriceCents is the price of one Period. UsageMultiple is its usage as a
// multiple of the smallest plan, 0 when the server does not tell it. StoreProducts holds only products of stores this
// version knows, and is nil when there is none.
type Plan struct {
	ID            string
	Name          string
	QuotaBytes    uint64
	PriceCents    uint64
	Currency      string
	Period        Period
	IsChargedNow  *bool
	IsRecommended bool
	UsageMultiple uint32
	StoreProducts []StoreProduct
}

// StoreProduct names a plan in an app store. BasePlanID is empty for a store without base plans.
type StoreProduct struct {
	Store      Store
	ProductID  string
	BasePlanID string
}
