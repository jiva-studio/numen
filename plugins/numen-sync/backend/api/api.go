// Package api is the JSON messages between the settings view of Numen Sync and its backend.
package api

// Service is the name of the service of the plugin.
const Service = "md.numen.sync"

// The methods of the service.
const (
	MethodListVaults               = "ListVaults"
	MethodListRemoteVaults         = "ListRemoteVaults"
	MethodConnectVault             = "ConnectVault"
	MethodPreviewConnect           = "PreviewConnect"
	MethodGetStatus                = "GetStatus"
	MethodWatchStatus              = "WatchStatus"
	MethodGetSubscription          = "GetSubscription"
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

// SyncPhase is the one state the sync of a vault, or of all the synced vaults of the device, is shown in.
type SyncPhase string

const (
	// SyncPhaseNone is a vault this device does not sync, or a device that syncs none.
	SyncPhaseNone SyncPhase = "none"
	// SyncPhaseNotSyncing is a sync that an error stops.
	SyncPhaseNotSyncing SyncPhase = "notSyncing"
	// SyncPhaseWaiting is a sync server that does not answer.
	SyncPhaseWaiting SyncPhase = "waiting"
	// SyncPhaseUpdatingKey is a vault that holds its changes until it has its new key.
	SyncPhaseUpdatingKey SyncPhase = "updatingKey"
	// SyncPhasePaused is a vault whose removals wait for an answer.
	SyncPhasePaused SyncPhase = "paused"
	// SyncPhaseConflict is a vault with files changed on two devices, or whose state could not be read.
	SyncPhaseConflict SyncPhase = "conflict"
	// SyncPhaseSyncing is a vault whose files move.
	SyncPhaseSyncing SyncPhase = "syncing"
	// SyncPhaseSynced is a vault with nothing to do.
	SyncPhaseSynced SyncPhase = "synced"
)

// Vault is a vault of this installation. Problem is the key of why the state of the vault could not be read; empty when
// it was. Failure is the key of why the last pass over the vault failed, with its params; empty when it did not.
type Vault struct {
	ID              string           `json:"id"`
	Name            string           `json:"name"`
	Path            string           `json:"path"`
	State           State            `json:"state"`
	Phase           SyncPhase        `json:"phase"`
	LastSyncedAt    string           `json:"lastSyncedAt"`
	ConflictCount   int              `json:"conflictCount"`
	PausedDeletions *PausedDeletions `json:"pausedDeletions"`
	RemoteID        string           `json:"remoteId"`
	SyncedBytes     uint64           `json:"syncedBytes"`
	TotalBytes      uint64           `json:"totalBytes"`
	PendingFiles    int              `json:"pendingFiles"`
	OnDemandFiles   int              `json:"onDemandFiles"`
	OnDemandBytes   uint64           `json:"onDemandBytes"`
	Problem         string           `json:"problem"`

	Failure       string            `json:"failure,omitempty"`
	FailureParams map[string]string `json:"failureParams,omitempty"`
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

// GetStatusResponse holds whether this device has an identity, whether the person chose Numen Sync on it, whether the server
// answers. IsReachable is false while IsSyncChosen is false: the server is not asked then. StopReason is the text of the
// error that stops the sync, as a key of the locale files, empty while none does, and Params the values of its
// parameters.
// SubscriptionChanges and CatalogChanges count the hinted changes since the backend started.
type GetStatusResponse struct {
	HasIdentity         bool              `json:"hasIdentity"`
	IsSyncChosen        bool              `json:"isSyncChosen"`
	IsReachable         bool              `json:"isReachable"`
	StopReason          string            `json:"stopReason"`
	Params              map[string]string `json:"params,omitempty"`
	SubscriptionChanges uint64            `json:"subscriptionChanges"`
	CatalogChanges      uint64            `json:"catalogChanges"`
}

// WatchStatusRequest asks for the status and the vaults of this device each time they change.
type WatchStatusRequest struct{}

// StatusChange is the status of this device and its vaults, as GetStatus and ListVaults answer them. Phase is the one phase
// of all its synced vaults.
type StatusChange struct {
	Status GetStatusResponse `json:"status"`
	Phase  SyncPhase         `json:"phase"`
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

// GetSubscriptionRequest asks for the subscription of the account.
type GetSubscriptionRequest struct{}

// GetSubscriptionResponse is the phase of the subscription of the account, which gates the changes Sync sends. HasIdentity is
// false when this device has none, and IsSyncChosen is false when the person did not choose Numen Sync on it; in both
// cases the server is not asked and Phase is empty.
type GetSubscriptionResponse struct {
	HasIdentity  bool  `json:"hasIdentity"`
	IsSyncChosen bool  `json:"isSyncChosen"`
	Phase        Phase `json:"phase"`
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

// The methods about what syncs beside the notes.
const (
	MethodListSyncedData = "ListSyncedData"
	MethodSetSyncedData  = "SetSyncedData"
)

// SyncedData is one declared entry of data that syncs beside the notes: its owner, empty for the core, its id, its
// texts by language and whether it syncs on this device.
type SyncedData struct {
	Owner        string            `json:"owner"`
	ID           string            `json:"id"`
	Titles       map[string]string `json:"titles"`
	Descriptions map[string]string `json:"descriptions"`
	IsOn         bool              `json:"isOn"`
}

// ListSyncedDataRequest asks what syncs beside the notes.
type ListSyncedDataRequest struct{}

// ListSyncedDataResponse holds the entries of the core, then those of the plugins.
type ListSyncedDataResponse struct {
	Entries []SyncedData `json:"entries"`
}

// SetSyncedDataRequest turns an entry on or off for every vault of this device.
type SetSyncedDataRequest struct {
	Owner string `json:"owner"`
	ID    string `json:"id"`
	IsOn  bool   `json:"isOn"`
}

// SetSyncedDataResponse is the answer to a switch that was kept.
type SetSyncedDataResponse struct{}
