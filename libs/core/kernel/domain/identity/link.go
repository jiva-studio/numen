package identity

import (
	"errors"
	"time"
)

var (
	// ErrLinkActive means a link is already in progress on this device.
	ErrLinkActive = errors.New("a link is already in progress")
	// ErrNoLink means no link is in progress on this device.
	ErrNoLink = errors.New("no link is in progress")
	// ErrNotRevoked means this device was not revoked.
	ErrNotRevoked = errors.New("this device was not revoked")
	// ErrLastDevice means a revoke would leave the account with no device.
	ErrLastDevice = errors.New("the last device of the account cannot be revoked")
	// ErrRevokeRaced means a device was added by the device to revoke while the revoke was made.
	ErrRevokeRaced = errors.New("a device was added while the revoke was made")
	// ErrNoChain means this device holds no chain file.
	ErrNoChain = errors.New("this device has no chain file")
	// ErrDeviceRevoked means the account revoked this device, which no link or revoke can start from.
	ErrDeviceRevoked = errors.New("this device was revoked")
	// ErrNoPendingRevoke means no revoke of the device waits for the server.
	ErrNoPendingRevoke = errors.New("no revoke of the device is pending")
)

type LinkRole string

const (
	LinkRoleHost   LinkRole = "host"
	LinkRoleJoiner LinkRole = "joiner"
)

type LinkMode string

const (
	LinkModeShow LinkMode = "show"
	LinkModeScan LinkMode = "scan"
)

type LinkPhase string

const (
	LinkPhaseWaitingForChannel LinkPhase = "WAITING_FOR_CHANNEL"
	LinkPhaseWaitingForPeer    LinkPhase = "WAITING_FOR_PEER"
	LinkPhaseConfirmPeer       LinkPhase = "CONFIRM_PEER"
	LinkPhaseWaitingForAccept  LinkPhase = "WAITING_FOR_ACCEPT"
	LinkPhasePublishing        LinkPhase = "PUBLISHING"
	LinkPhaseConfirmAccount    LinkPhase = "CONFIRM_ACCOUNT"
	LinkPhaseLinked            LinkPhase = "LINKED"
	LinkPhaseFailed            LinkPhase = "FAILED"
	LinkPhaseCanceled          LinkPhase = "CANCELED"
)

type LinkReason string

const (
	LinkReasonDeclined          LinkReason = "declined"
	LinkReasonDeviceHasIdentity LinkReason = "device_has_identity"
	LinkReasonStaleChain        LinkReason = "stale_chain"
	LinkReasonCanceled          LinkReason = "canceled"
	LinkReasonExpired           LinkReason = "expired"
	LinkReasonInvalid           LinkReason = "invalid"
)

// Link is what a window shows of the link in progress. It holds no key; QRText is set in mode show only.
type Link struct {
	Phase              LinkPhase
	Mode               LinkMode
	Role               LinkRole
	QRText             string
	DeviceName         string
	DeviceFingerprint  string
	PeerName           string
	PeerFingerprint    string
	AccountFingerprint string
	Reason             LinkReason
}

// Device is one device of the account as the list of devices shows it. IsAddedWithWords marks a device the recovery words
// added, not another device. RemovedBy is the name of the device that removed a revoked one, empty where the recovery words
// removed it.
type Device struct {
	Name             string
	Fingerprint      string
	AddedAt          time.Time
	IsThis           bool
	IsRevoked        bool
	IsAddedWithWords bool
	RemovedBy        string
	RemovedAt        time.Time
	Removal          DeviceRemoval
	RemovalDetail    string
}

// DeviceRemoval is where the removal of a device stands until the server took its revoke.
type DeviceRemoval int

const (
	// RemovalNone is a device with no removal asked for.
	RemovalNone DeviceRemoval = iota
	// RemovalPending is a revoke that waits for the plugins that carry it to the server.
	RemovalPending
	// RemovalSignedOut is a device whose sessions the server ended; its revoke still waits.
	RemovalSignedOut
	// RemovalHeld is a revoke held because the device wrote entries of logs no plugin on this device keeps.
	RemovalHeld
	// RemovalFailed is a revoke that ended without the server taking it; the device stays.
	RemovalFailed
)

// RevokeProgress is how the revoke of a device goes at the server, as the plugin that publishes it tells the core.
type RevokeProgress int

const (
	// RevokeSignedOut means the server ended the sessions of the device.
	RevokeSignedOut RevokeProgress = iota + 1
	// RevokeHeld means the server holds log entries of the device that no plugin on this device bounded.
	RevokeHeld
	// RevokeBoundaryStale means the server found a log past a boundary of the revoke: the answers are asked for again.
	RevokeBoundaryStale
	// RevokeFailed means the revoke cannot go out: it ends and the device stays.
	RevokeFailed
)

// LinkWork is what the courier of a link carries: opaque blobs for the other side and the channel.
type LinkWork struct {
	Version      uint64
	IsActive     bool
	WantsChannel bool
	ChannelID    []byte
	Server       string
	Outbound     [][]byte
	IsClosed     bool
	IsJoined     bool
}

// ChainPublish is a chain the server must hold before the core goes on. A revoke is ready once every enabled plugin that keeps
// logs of the account answered it, and bounded when one of them gave the boundaries of its logs. IsAnswerDue tells the plugin that
// asks that it has not answered or that it declined. StaleChainLength is the length of a longer chain the server holds, 0 for none.
type ChainPublish struct {
	IsPending        bool
	Chain            []byte
	IsReady          bool
	IsBounded        bool
	RevokedDevice    []byte
	IsAnswerDue      bool
	Progress         RevokeProgress
	StaleChainLength uint32
}
