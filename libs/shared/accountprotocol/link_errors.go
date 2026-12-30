package accountprotocol

import "errors"

var (
	// ErrChannelGone means the link channel is unknown, expired or closed; the server does not say which.
	ErrChannelGone = errors.New("the link channel is not there")
	// ErrLinkBusy means another wait on the same side of the channel is running.
	ErrLinkBusy = errors.New("the link channel is already waited on")
	// ErrRateLimited means the server refused the call to keep the limits of the relay.
	ErrRateLimited = errors.New("the account server limits the link calls")
)

// ChainStaleError means the chain presented does not extend the chain the server stores. Head is the stored chain.
type ChainStaleError struct{ Head []byte }

func (ChainStaleError) Error() string { return "the server holds a newer chain" }

// DeviceRevokedError means the device proved its key but the account revoked it. Chain is the stored chain.
type DeviceRevokedError struct{ Chain []byte }

func (DeviceRevokedError) Error() string { return "this device was revoked" }

// ErrAccountDeleted means the server refused the sign-in because the account was deleted and the sign-in did not ask to
// open it again, or the server has not erased the account yet.
var ErrAccountDeleted = errors.New("the account was deleted")

// ErrRevokeBoundaryStale means a revoke in the presented chain leaves out a log that holds an entry of the revoked device, or names a
// position the stored log has passed or holds with another hash. The caller reads the heads again.
var ErrRevokeBoundaryStale = errors.New("the logs of the account moved past the revoke")
