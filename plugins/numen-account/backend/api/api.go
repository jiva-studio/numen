// Package api is the JSON messages between the views of Numen Account and its backend.
package api

// Service is the name of the service of the plugin.
const Service = "md.numen.account"

// The methods of the service.
const (
	MethodGetSubscription      = "GetSubscription"
	MethodCreateCheckout       = "CreateCheckout"
	MethodListPlans            = "ListPlans"
	MethodChangePlan           = "ChangePlan"
	MethodLinkSubscription     = "LinkSubscription"
	MethodUnlinkSubscription   = "UnlinkSubscription"
	MethodResumeSubscription   = "ResumeSubscription"
	MethodPrepareStorePurchase = "PrepareStorePurchase"
	MethodReportStorePurchase  = "ReportStorePurchase"
	MethodRestoreStorePurchase = "RestoreStorePurchase"
	MethodCreatePortalSession  = "CreatePortalSession"
	MethodGetAccountState      = "GetAccountState"
	MethodDeleteCloudData      = "DeleteCloudData"
	MethodExportAccountData    = "ExportAccountData"
	MethodGetBackup            = "GetBackup"
	MethodMarkBackedUp         = "MarkBackedUp"
	MethodGetOrCreateIdentity  = "GetOrCreateIdentity"
	MethodSendFeedback         = "SendFeedback"
)

// Phase is where the subscription of the account stands, as the account server tells it.
type Phase string

const (
	// PhaseNone is an account that never had a subscription.
	PhaseNone Phase = "none"
	// PhaseActive is a paid period that runs.
	PhaseActive Phase = "active"
	// PhaseGrace is a period that ended and whose changes are still sent.
	PhaseGrace Phase = "grace"
	// PhaseReadOnly is an account whose vaults in the cloud can only be read.
	PhaseReadOnly Phase = "readOnly"
	// PhaseDeleted is an account whose vaults the cloud deleted.
	PhaseDeleted Phase = "deleted"
)

// Role is what the account is to the subscription.
type Role string

const (
	// RoleOwner is the account that purchased the subscription.
	RoleOwner Role = "owner"
	// RoleMember is an account the subscription was linked to.
	RoleMember Role = "member"
)

// Action is an operation on the subscription that the server allows the account.
type Action string

const (
	// ActionChangePlan moves the subscription to another plan.
	ActionChangePlan Action = "changePlan"
	// ActionOpenBillingPortal opens the page where the subscription is managed.
	ActionOpenBillingPortal Action = "openBillingPortal"
	// ActionUnlink releases the subscription the account was given.
	ActionUnlink Action = "unlink"
	// ActionResume takes back the cancellation of a subscription that does not renew.
	ActionResume Action = "resume"
)

// Store is where the subscription was bought and where the person manages it.
type Store string

const (
	// StoreWebsite is a payment page of the seller, or a license key bought there.
	StoreWebsite    Store = "website"
	StoreGooglePlay Store = "googlePlay"
	StoreAppStore   Store = "appStore"
	// StoreOther is a store this version does not know.
	StoreOther Store = "other"
)

// GetSubscriptionRequest asks for the subscription of the account.
type GetSubscriptionRequest struct{}

// GetSubscriptionResponse is the subscription of the account. HasIdentity is false when this device has none, and IsChosen
// is false while the person did not choose on this device to use the account server; the server is not asked then and
// Phase is empty. A time is RFC 3339, and empty when the server sent none. Plan is the id of the plan, empty while the phase is
// none; QuotaBytes is 0 then. UsedBytes may be above QuotaBytes. Role and Actions are what the server sent: Role is empty
// and Actions has none when it sent none, and the view offers only the listed actions. IsCanceled is true while the subscription
// does not renew; it stays in its phase until PeriodEndAt. Store is empty when the server sent none. IsPaymentFailed is true while
// the store may still charge a payment that failed, and nothing can be bought then.
type GetSubscriptionResponse struct {
	HasIdentity     bool     `json:"hasIdentity"`
	IsChosen        bool     `json:"isChosen"`
	Phase           Phase    `json:"phase"`
	PeriodEndAt     string   `json:"periodEndAt"`
	WritesEndAt     string   `json:"writesEndAt"`
	DeleteAt        string   `json:"deleteAt"`
	Plan            string   `json:"plan"`
	QuotaBytes      uint64   `json:"quotaBytes"`
	UsedBytes       uint64   `json:"usedBytes"`
	IsCanceled      bool     `json:"isCanceled,omitempty"`
	Role            Role     `json:"role,omitempty"`
	Actions         []Action `json:"actions,omitempty"`
	Store           Store    `json:"store,omitempty"`
	IsPaymentFailed bool     `json:"isPaymentFailed,omitempty"`
}

// CreateCheckoutRequest asks for a payment page for the plan with this id. RequestID names the action of the person and is sent
// again unchanged when the person retries it, so the server opens one checkout for it.
type CreateCheckoutRequest struct {
	Plan      string `json:"plan"`
	RequestID string `json:"requestId"`
}

// CreateCheckoutResponse is the address of the payment page.
type CreateCheckoutResponse struct {
	CheckoutURL string `json:"checkoutUrl"`
}

// ListPlansRequest asks for the plans the account server sells.
type ListPlansRequest struct{}

// Period is how often a plan bills.
type Period string

const (
	// PeriodMonth is a plan that bills every month.
	PeriodMonth Period = "month"
	// PeriodYear is a plan that bills every year.
	PeriodYear Period = "year"
)

// Plan is a plan of the account server: its id, its name, how many bytes it holds, its price for one period in cents
// of the currency and that period. The price is information; the payment page holds the one that is charged.
// UsageMultiple is its usage as a multiple of the smallest plan, 0 when the server does not tell it. StoreProducts are the
// products of the app stores that sell the plan.
type Plan struct {
	ID            string         `json:"id"`
	Name          string         `json:"name"`
	QuotaBytes    uint64         `json:"quotaBytes"`
	PriceCents    uint64         `json:"priceCents"`
	Currency      string         `json:"currency"`
	Period        Period         `json:"period"`
	IsChargedNow  *bool          `json:"isChargedNow,omitempty"`
	IsRecommended bool           `json:"isRecommended,omitempty"`
	UsageMultiple uint32         `json:"usageMultiple,omitempty"`
	StoreProducts []StoreProduct `json:"storeProducts,omitempty"`
}

// StoreProduct names a plan in an app store. BasePlanID is empty for a store without base plans.
type StoreProduct struct {
	Store      Store  `json:"store"`
	ProductID  string `json:"productId"`
	BasePlanID string `json:"basePlanId"`
}

// ListPlansResponse holds the plans ascending by quota and then by period.
type ListPlansResponse struct {
	Plans []Plan `json:"plans"`
}

// ChangePlanRequest asks to move the active subscription to the plan with this id. RequestID names the action of the person and
// is sent again unchanged when the person retries it, so the server changes the plan once for it.
type ChangePlanRequest struct {
	Plan      string `json:"plan"`
	RequestID string `json:"requestId"`
}

// ChangePlanResponse is the subscription after the change.
type ChangePlanResponse struct {
	Subscription GetSubscriptionResponse `json:"subscription"`
}

// CreatePortalSessionRequest asks for the address of the page where the person manages the subscription.
type CreatePortalSessionRequest struct{}

type CreatePortalSessionResponse struct {
	PortalURL string `json:"portalUrl"`
}

// GetAccountStateRequest asks whether this device deleted the cloud data of the account.
type GetAccountStateRequest struct{}

// GetAccountStateResponse is the state of the deletion of the account. HasIdentity is false on a device with no identity.
// Account is the account fingerprint, the name of the account that the person types to confirm a deletion. IsDeleted is
// true once this device deleted the cloud data, until a sign-in succeeds again.
type GetAccountStateResponse struct {
	HasIdentity bool   `json:"hasIdentity"`
	Account     string `json:"account"`
	IsDeleted   bool   `json:"isDeleted"`
}

// DeleteCloudDataRequest asks the server to delete the account. Nothing restores it.
type DeleteCloudDataRequest struct{}

type DeleteCloudDataResponse struct{}

// ExportAccountDataRequest asks for what the server holds of the account.
type ExportAccountDataRequest struct{}

// ExportAccountDataResponse is the JSON document of what the server holds of the account, as text.
type ExportAccountDataResponse struct {
	Document string `json:"document"`
}

// LinkRefusal says why the server did not link a license key. The empty value means the key is linked.
type LinkRefusal string

const (
	LinkRefusalNoSuchKey          LinkRefusal = "noSuchKey"
	LinkRefusalKeyUsed            LinkRefusal = "keyUsed"
	LinkRefusalAlreadySubscribed  LinkRefusal = "alreadySubscribed"
	LinkRefusalPaymentReversed    LinkRefusal = "paymentReversed"
	LinkRefusalTooManyAttempts    LinkRefusal = "tooManyAttempts"
	LinkRefusalBillingUnavailable LinkRefusal = "billingUnavailable"
)

// LinkSubscriptionRequest asks to link the license key, as the person typed it, to the account.
type LinkSubscriptionRequest struct {
	LicenseKey string `json:"licenseKey"`
}

// LinkSubscriptionResponse is the subscription after the link, or the refusal and, for too many attempts, the seconds to wait.
type LinkSubscriptionResponse struct {
	Subscription      GetSubscriptionResponse `json:"subscription"`
	Refusal           LinkRefusal             `json:"refusal,omitempty"`
	RetryAfterSeconds int                     `json:"retryAfterSeconds,omitempty"`
}

// UnlinkSubscriptionRequest asks to release the subscription the account was given. RequestID names the action of the person and
// is sent again unchanged when the person retries it, so the server releases the subscription once for it.
type UnlinkSubscriptionRequest struct {
	RequestID string `json:"requestId"`
}

// UnlinkSubscriptionResponse is the subscription of the account after the release.
type UnlinkSubscriptionResponse struct {
	Subscription GetSubscriptionResponse `json:"subscription"`
}

// ResumeSubscriptionRequest asks to take back the cancellation of the subscription. RequestID names the action of the
// person and is sent again unchanged when the person retries it.
type ResumeSubscriptionRequest struct {
	RequestID string `json:"requestId"`
}

// ResumeSubscriptionResponse is the subscription of the account after the resumption.
type ResumeSubscriptionResponse struct {
	Subscription GetSubscriptionResponse `json:"subscription"`
}

// PrepareStorePurchaseRequest asks whether the account may buy the plan with this id in the app store.
type PrepareStorePurchaseRequest struct {
	Plan  string `json:"plan"`
	Store Store  `json:"store"`
}

// PrepareStorePurchaseResponse is the id the app gives to the app store with the purchase.
type PrepareStorePurchaseResponse struct {
	PurchaserID string `json:"purchaserId"`
}

// ReportStorePurchaseRequest reports a paid purchase. PurchaseToken is what the app store gave the app for it.
type ReportStorePurchaseRequest struct {
	Store         Store  `json:"store"`
	PurchaseToken string `json:"purchaseToken"`
}

// StorePurchaseError says why the server did not give the subscription of a purchase to the account. The empty value
// means it did.
type StorePurchaseError string

const (
	// StorePurchaseErrorAlreadySubscribed is an account with another subscription that is not over.
	StorePurchaseErrorAlreadySubscribed StorePurchaseError = "alreadySubscribed"
	// StorePurchaseErrorOtherIdentity is a purchase whose subscription the server gave to another account before.
	StorePurchaseErrorOtherIdentity StorePurchaseError = "otherIdentity"
	// StorePurchaseErrorEnded is a purchase whose subscription is over, refunded or revoked.
	StorePurchaseErrorEnded StorePurchaseError = "ended"
	// StorePurchaseErrorUnknownPurchase is a purchase the app store does not know or that is not paid.
	StorePurchaseErrorUnknownPurchase StorePurchaseError = "unknownPurchase"
)

// ReportStorePurchaseResponse is the subscription of the account after the report, or the reason the purchase was
// refused.
type ReportStorePurchaseResponse struct {
	Subscription GetSubscriptionResponse `json:"subscription"`
	Error        StorePurchaseError      `json:"error,omitempty"`
}

// RestoreStorePurchaseRequest asks for the subscription of a purchase of the app store, also one of another identity.
// PurchaseToken is what the app store gave the app for it.
type RestoreStorePurchaseRequest struct {
	Store         Store  `json:"store"`
	PurchaseToken string `json:"purchaseToken"`
}

// RestoreStorePurchaseResponse is the subscription of the account after the move, or the reason the purchase was refused:
// alreadySubscribed, ended or unknownPurchase.
type RestoreStorePurchaseResponse struct {
	Subscription GetSubscriptionResponse `json:"subscription"`
	Error        StorePurchaseError      `json:"error,omitempty"`
}

// GetBackupRequest asks whether the account server records a backup of the identity of the account.
type GetBackupRequest struct{}

// GetBackupResponse is the record of the backup. HasIdentity is false on a device with no identity. BackedUpAt is RFC 3339,
// and empty while the server records no backup.
type GetBackupResponse struct {
	HasIdentity bool   `json:"hasIdentity"`
	BackedUpAt  string `json:"backedUpAt"`
}

// MarkBackedUpRequest records at the account server that the identity of the account is backed up.
type MarkBackedUpRequest struct{}

// MarkBackedUpResponse is the time of the first record of the backup, RFC 3339.
type MarkBackedUpResponse struct {
	BackedUpAt string `json:"backedUpAt"`
}

// GetOrCreateIdentityRequest asks for the identity of this device, created where there is none unless IsReadOnly is
// set.
type GetOrCreateIdentityRequest struct {
	IsReadOnly bool `json:"isReadOnly"`
}

// GetOrCreateIdentityResponse holds whether the backup of the identity is made.
type GetOrCreateIdentityResponse struct {
	IsBackedUp bool `json:"isBackedUp"`
}

// FeedbackRating is what the person thinks of a reply. It is empty for feedback without a rating.
type FeedbackRating string

const (
	// FeedbackRatingUp is a good reply.
	FeedbackRatingUp FeedbackRating = "up"
	// FeedbackRatingDown is a bad reply.
	FeedbackRatingDown FeedbackRating = "down"
)

// SendFeedbackRequest is one item of feedback. ID is made by the caller and is the same on every retry, Topic names what
// the feedback is about, and Conversation is there only when the person added it.
type SendFeedbackRequest struct {
	ID           string         `json:"id"`
	Topic        string         `json:"topic"`
	Rating       FeedbackRating `json:"rating,omitempty"`
	Comment      string         `json:"comment,omitempty"`
	Question     string         `json:"question,omitempty"`
	Reply        string         `json:"reply,omitempty"`
	Model        string         `json:"model,omitempty"`
	Platform     string         `json:"platform,omitempty"`
	AppVersion   string         `json:"appVersion,omitempty"`
	Conversation string         `json:"conversation,omitempty"`
}

// SendFeedbackResponse is empty: the item is stored.
type SendFeedbackResponse struct{}
