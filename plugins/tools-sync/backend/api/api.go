// Package api is the JSON messages between the settings view of Numen Sync and its backend.
package api

// Service is the name of the service of the plugin.
const Service = "md.numen.tools.sync"

// The methods of the service.
const (
	MethodListVaults               = "ListVaults"
	MethodListRemoteVaults         = "ListRemoteVaults"
	MethodConnectVault             = "ConnectVault"
	MethodPreviewConnect           = "PreviewConnect"
	MethodGetStatus                = "GetStatus"
	MethodWatchStatus              = "WatchStatus"
	MethodGetSubscription          = "GetSubscription"
	MethodCreateCheckout           = "CreateCheckout"
	MethodListPlans                = "ListPlans"
	MethodChangePlan               = "ChangePlan"
	MethodLinkSubscription         = "LinkSubscription"
	MethodUnlinkSubscription       = "UnlinkSubscription"
	MethodResumeSubscription       = "ResumeSubscription"
	MethodCreatePortalSession      = "CreatePortalSession"
	MethodGetAccountState          = "GetAccountState"
	MethodDeleteCloudData          = "DeleteCloudData"
	MethodExportAccountData        = "ExportAccountData"
	MethodGetShare                 = "GetShare"
	MethodListShares               = "ListShares"
	MethodRemoveReader             = "RemoveReader"
	MethodStopShare                = "StopShare"
	MethodListReceived             = "ListReceived"
	MethodLeaveShare               = "LeaveShare"
	MethodStopSyncingVault         = "StopSyncingVault"
	MethodDeleteCloudVault         = "DeleteCloudVault"
	MethodStartShareInvitation     = "StartShareInvitation"
	MethodListShareInvitations     = "ListShareInvitations"
	MethodRevokeShareInvitation    = "RevokeShareInvitation"
	MethodListShareRequests        = "ListShareRequests"
	MethodApproveShareRequest      = "ApproveShareRequest"
	MethodDeclineShareRequest      = "DeclineShareRequest"
	MethodPreviewShareInvitation   = "PreviewShareInvitation"
	MethodAcceptShareInvitation    = "AcceptShareInvitation"
	MethodGetShareInvitationStatus = "GetShareInvitationStatus"
	MethodFetchFile                = "FetchFile"
	MethodDropDownload             = "DropDownload"
	MethodGetDownloads             = "GetDownloads"
	MethodGetDownloadProgress      = "GetDownloadProgress"
	MethodSuspend                  = "Suspend"
	MethodResume                   = "Resume"
)

// State is how a vault of this device stands to the synced vaults.
type State string

const (
	// StateNotConnected is a vault that is not tied to a synced vault.
	StateNotConnected State = "notConnected"
	// StateConnected is a vault tied to a synced vault.
	StateConnected State = "connected"
	// StateCopy is a vault whose folder is a copy of a connected vault.
	StateCopy State = "copy"
	// StateReceived is a vault that holds a folder another person shares.
	StateReceived State = "received"
)

// Mode is how a vault is connected.
type Mode string

const (
	// ModeNew makes a synced vault of the vault.
	ModeNew Mode = "new"
	// ModeExisting ties the vault to a synced vault of the account.
	ModeExisting Mode = "existing"
)

// Vault is a vault of this installation. Problem is why the state of the vault could not be read; empty when it was.
type Vault struct {
	ID              string           `json:"id"`
	Name            string           `json:"name"`
	Path            string           `json:"path"`
	State           State            `json:"state"`
	LastSyncedAt    string           `json:"lastSyncedAt"`
	ConflictCount   int              `json:"conflictCount"`
	PausedDeletions *PausedDeletions `json:"pausedDeletions"`
	RemoteID        string           `json:"remoteId"`
	Syncing         bool             `json:"syncing"`
	SyncedBytes     uint64           `json:"syncedBytes"`
	TotalBytes      uint64           `json:"totalBytes"`
	PendingFiles    int              `json:"pendingFiles"`
	OnDemandFiles   int              `json:"onDemandFiles"`
	OnDemandBytes   uint64           `json:"onDemandBytes"`
	Problem         string           `json:"problem"`
}

// ListVaultsRequest asks for every vault of the installation.
type ListVaultsRequest struct{}

type ListVaultsResponse struct {
	Vaults []Vault `json:"vaults"`
}

// RemoteVault is a synced vault of the account.
type RemoteVault struct {
	RemoteID    string `json:"remoteId"`
	Name        string `json:"name"`
	IsConnected bool   `json:"isConnected"`
	SizeBytes   uint64 `json:"sizeBytes"`
}

// ListRemoteVaultsRequest asks for the synced vaults of the account.
type ListRemoteVaultsRequest struct{}

// ListRemoteVaultsResponse is the synced vaults of the account.
type ListRemoteVaultsResponse struct {
	Vaults []RemoteVault `json:"vaults"`
}

// ConnectVaultRequest connects a vault. RemoteID names the synced vault for ModeExisting.
type ConnectVaultRequest struct {
	VaultID  string `json:"vaultId"`
	Mode     Mode   `json:"mode"`
	RemoteID string `json:"remoteId,omitempty"`
}

// PreviewConnectRequest asks how many notes of a vault differ from the notes of a synced vault.
type PreviewConnectRequest struct {
	VaultID  string `json:"vaultId"`
	RemoteID string `json:"remoteId"`
}

// PreviewConnectResponse is the number of notes that have another text on each side.
type PreviewConnectResponse struct {
	DifferCount int `json:"differCount"`
}

// ConnectVaultResponse is the answer to a connection that went through.
type ConnectVaultResponse struct{}

// GetStatusRequest asks how sync stands.
type GetStatusRequest struct{}

// StatusItem is a warning of sync.
type StatusItem struct {
	Key  string `json:"key"`
	Text string `json:"text"`
}

// GetStatusResponse holds whether this device has an identity, whether the person chose Numen Sync on it, whether the server
// answers and what warns. IsReachable is false while IsSyncChosen is false: the server is not asked then.
// SubscriptionChanges and CatalogChanges count the hinted changes since the backend started.
type GetStatusResponse struct {
	HasIdentity         bool         `json:"hasIdentity"`
	IsSyncChosen        bool         `json:"isSyncChosen"`
	IsReachable         bool         `json:"isReachable"`
	Items               []StatusItem `json:"items"`
	SubscriptionChanges uint64       `json:"subscriptionChanges"`
	CatalogChanges      uint64       `json:"catalogChanges"`
}

// WatchStatusRequest asks for the status and the vaults of this device each time they change.
type WatchStatusRequest struct{}

// StatusChange is the status of this device and its vaults, as GetStatus and ListVaults answer them.
type StatusChange struct {
	Status GetStatusResponse `json:"status"`
	Vaults []Vault           `json:"vaults"`
}

// Phase is where the subscription of the account stands, as the sync server tells it.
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

// GetSubscriptionRequest asks for the subscription of the account.
type GetSubscriptionRequest struct{}

// GetSubscriptionResponse is the subscription of the account. HasIdentity is false when this device has none, and
// IsSyncChosen is false when the person did not choose Numen Sync on it; in both cases the server is not asked and Phase
// is empty. A time is RFC 3339, and empty when the server sent none. Plan is the id of the plan, empty while the phase is
// none; QuotaBytes is 0 then. UsedBytes may be above QuotaBytes. Role and Actions are what the server sent: Role is empty
// and Actions has none when it sent none, and the view offers only the listed actions. IsCanceled is true while the subscription
// does not renew; it stays in its phase until PeriodEndAt.
type GetSubscriptionResponse struct {
	HasIdentity  bool     `json:"hasIdentity"`
	IsSyncChosen bool     `json:"isSyncChosen"`
	Phase        Phase    `json:"phase"`
	PeriodEndAt  string   `json:"periodEndAt"`
	WritesEndAt  string   `json:"writesEndAt"`
	DeleteAt     string   `json:"deleteAt"`
	Plan         string   `json:"plan"`
	QuotaBytes   uint64   `json:"quotaBytes"`
	UsedBytes    uint64   `json:"usedBytes"`
	IsCanceled   bool     `json:"isCanceled,omitempty"`
	Role         Role     `json:"role,omitempty"`
	Actions      []Action `json:"actions,omitempty"`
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

// ListPlansRequest asks for the plans the sync server sells.
type ListPlansRequest struct{}

// Period is how often a plan bills.
type Period string

const (
	// PeriodMonth is a plan that bills every month.
	PeriodMonth Period = "month"
	// PeriodYear is a plan that bills every year.
	PeriodYear Period = "year"
)

// Plan is a plan of the sync server: its id, its name, how many bytes it holds, its price for one period in cents
// of the currency and that period. The price is information; the payment page holds the one that is charged.
type Plan struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	QuotaBytes   uint64 `json:"quotaBytes"`
	PriceCents   uint64 `json:"priceCents"`
	Currency     string `json:"currency"`
	Period       Period `json:"period"`
	IsChargedNow *bool  `json:"isChargedNow,omitempty"`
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

// FetchFileRequest asks to download the absent file at Path of a vault.
type FetchFileRequest struct {
	VaultID string `json:"vaultId"`
	Path    string `json:"path"`
}

// FetchFileResponse is the answer to a download that went through.
type FetchFileResponse struct{}

// DropDownloadRequest asks to remove the download of the file at Path of a vault.
type DropDownloadRequest struct {
	VaultID string `json:"vaultId"`
	Path    string `json:"path"`
}

// DropDownloadResponse is the answer to a removal that went through.
type DropDownloadResponse struct{}

// GetDownloadsRequest asks for the downloads that run.
type GetDownloadsRequest struct{}

// Download is a download that runs: the bytes that came and the bytes of the file.
type Download struct {
	VaultID string `json:"vaultId"`
	Path    string `json:"path"`
	Bytes   int64  `json:"bytes"`
	Total   int64  `json:"total"`
}

type GetDownloadsResponse struct {
	Downloads []Download `json:"downloads"`
}

// GetDownloadProgressRequest asks how far the download of the file at Path of the vault has come.
type GetDownloadProgressRequest struct {
	VaultID string `json:"vaultId"`
	Path    string `json:"path"`
}

// GetDownloadProgressResponse is how far a running download has come. IsKnown is false when none runs.
type GetDownloadProgressResponse struct {
	IsKnown    bool  `json:"isKnown"`
	BytesDone  int64 `json:"bytesDone"`
	BytesTotal int64 `json:"bytesTotal"`
}

// SuspendRequest tells that the application left the screen.
type SuspendRequest struct{}

// SuspendResponse is the answer to a suspension that stopped the sync.
type SuspendResponse struct{}

// ResumeRequest tells that the application is on the screen again.
type ResumeRequest struct{}

// ResumeResponse is the answer to a resumption that started the sync.
type ResumeResponse struct{}

// MethodResolveDeletions answers the pause before many removals.
const MethodResolveDeletions = "ResolveDeletions"

// Direction is which way the removals that wait for an answer go.
type Direction string

const (
	// DirectionSend is removals of this device that wait to be sent.
	DirectionSend Direction = "send"
	// DirectionApply is removals of another device that wait to be applied here.
	DirectionApply Direction = "apply"
)

// Choice is the answer to the removals that wait.
type Choice string

const (
	// ChoiceRemove goes on with the removals.
	ChoiceRemove Choice = "remove"
	// ChoiceKeep restores the files.
	ChoiceKeep Choice = "keep"
)

// PausedDeletions is the removals of a vault that wait for an answer. Direction says which way they go. ID names the
// pause, and an answer carries it back.
type PausedDeletions struct {
	ID        string    `json:"id"`
	Count     int       `json:"count"`
	Tracked   int       `json:"tracked"`
	Direction Direction `json:"direction"`
}

// ResolveDeletionsRequest answers the pause PauseID of a vault. An answer for a pause that no longer waits is refused.
type ResolveDeletionsRequest struct {
	VaultID string `json:"vaultId"`
	PauseID string `json:"pauseId"`
	Choice  Choice `json:"choice"`
}

// ResolveDeletionsResponse is the answer to a choice that was taken.
type ResolveDeletionsResponse struct{}

// StopSyncingVaultRequest asks to stop syncing a vault on this device. The files stay; the synced vault on the server
// stays too, unless DeleteCloudCopy is set.
type StopSyncingVaultRequest struct {
	VaultID         string `json:"vaultId"`
	DeleteCloudCopy bool   `json:"deleteCloudCopy"`
}

type StopSyncingVaultResponse struct{}

// DeleteCloudVaultRequest asks to delete a synced vault of the account from the cloud. Every device that syncs it
// stops, and the vault cannot be restored.
type DeleteCloudVaultRequest struct {
	RemoteID string `json:"remoteId"`
}

type DeleteCloudVaultResponse struct{}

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

// MethodGetOrCreateIdentity has the host create the identity of this device where there is none and reports whether
// its backup is made.
const MethodGetOrCreateIdentity = "GetOrCreateIdentity"

// GetOrCreateIdentityRequest asks for the identity of this device, created where there is none unless IsReadOnly is
// set.
type GetOrCreateIdentityRequest struct {
	IsReadOnly bool `json:"isReadOnly"`
}

// GetOrCreateIdentityResponse holds whether the backup of the identity is made.
type GetOrCreateIdentityResponse struct {
	IsBackedUp bool `json:"isBackedUp"`
}
