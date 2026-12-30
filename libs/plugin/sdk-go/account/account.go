// Package account lets a plugin with the permission identity ask the host to sign with the key of this
// device, and read what is public of the identity of this device. The key never leaves the host: the plugin
// sends a message and gets a signature, made under the id of the plugin, so a signature a plugin gets
// is never valid for another plugin.
package account

import (
	"context"
	"errors"
	"fmt"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/internal/transport"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

const (
	maxMessageSize    = 4096
	maxSealedData     = 32 << 10
	maxSealedOverhead = 256
	maxSealedBox      = 1 << 10
)

var (
	// ErrNoIdentity means this device holds no identity yet.
	ErrNoIdentity = errors.New("no identity on this device")
	// ErrCannotOpen means sealed data does not open for this plugin, context and account.
	ErrCannotOpen = errors.New("the sealed data cannot be opened")
	// ErrNoPendingRestore means no identity restored from its words waits on this device to be joined to a chain of its root.
	ErrNoPendingRestore = errors.New("no restore is pending on this device")
	// ErrInvalidChain means the chain does not verify, does not belong to the recovery words or is older than the chain mark of the
	// recovery kit.
	ErrInvalidChain = errors.New("the account chain is not valid for the recovery words")
	// ErrNoLink means no link is in progress on this device.
	ErrNoLink = errors.New("no link is in progress on this device")
	// ErrNoPendingRevoke means no revoke of the device waits for the server.
	ErrNoPendingRevoke = errors.New("no revoke of the device is pending")
	// ErrKeyStore means the key store of the machine, the system keychain or the credentials file used without one,
	// refused to read or keep the identity.
	ErrKeyStore = errors.New("the key store failed")

	errMessageSize = errors.New("the message to sign has 1 to 4096 bytes")
	errDataSize    = errors.New("the data to seal has at most 32 KiB")
	errBoxSize     = errors.New("the box to open has at most 1 KiB")
)

// PublicIdentity is what is public of the identity of this device.
//
//numen:api
type PublicIdentity struct {
	// AccountFingerprint names the account, in groups of four hexadecimal digits.
	AccountFingerprint string
	// DeviceFingerprint names this device.
	DeviceFingerprint string
	// DeviceSignKey is the Ed25519 public key of this device, 32 bytes.
	DeviceSignKey []byte
	// Chain is the signed device chain of the account.
	Chain []byte
	// KeyEpoch is the epoch of the account keys of this device, 0 until a device is revoked.
	KeyEpoch uint32
	// ChainLength is the number of entries of Chain.
	ChainLength uint32
	// IsRevoked is true when the account revoked this device.
	IsRevoked bool
	// IsBackedUp is true once the backup of the identity is made: the check of three of its recovery words.
	IsBackedUp bool
}

// Client asks the host for the identity of this device.
type Client struct {
	rpc numenv1connect.HostAccountServiceClient
}

// NewClient returns the client of the host at the endpoint, sending its calls with the default HTTP client.
func NewClient(endpoint hostcall.Endpoint) *Client {
	return newClientOver(transport.GetHTTPClient(), endpoint)
}

func newClientOver(httpClient connect.HTTPClient, endpoint hostcall.Endpoint) *Client {
	return &Client{rpc: numenv1connect.NewHostAccountServiceClient(httpClient, endpoint.BaseURL, transport.BuildOptions(endpoint)...)}
}

// SignAsDevice returns the signature of the key of this device over the message, 64 bytes, made under the
// id of this plugin. The message has 1 to 4096 bytes. It returns ErrNoIdentity where the device holds none.
func (c *Client) SignAsDevice(ctx context.Context, message []byte) ([]byte, error) {
	if len(message) == 0 || len(message) > maxMessageSize {
		return nil, errMessageSize
	}
	response, err := c.rpc.SignAsDevice(ctx, connect.NewRequest(&v1.SignAsDeviceRequest{Message: message}))
	if err != nil {
		return nil, err
	}
	if err := readErrorCode(response.Msg.GetError()); err != nil {
		return nil, err
	}
	return response.Msg.GetSignature(), nil
}

// GetPublicIdentity returns what is public of the identity of this device. It returns ErrNoIdentity where
// the device holds none.
func (c *Client) GetPublicIdentity(ctx context.Context) (PublicIdentity, error) {
	response, err := c.rpc.GetPublicIdentity(ctx, connect.NewRequest(&v1.GetPublicIdentityRequest{}))
	if err != nil {
		return PublicIdentity{}, err
	}
	return readPublicIdentity(response.Msg)
}

// GetOrCreateIdentity returns what is public of the identity of this device, as GetPublicIdentity does, and makes the
// host create the identity, without showing its words, where the device holds none. Call it before a request a person
// made, never for a read. It returns ErrKeyStore where the key store refuses; no identity is created then.
func (c *Client) GetOrCreateIdentity(ctx context.Context) (PublicIdentity, error) {
	response, err := c.rpc.GetOrCreateIdentity(ctx, connect.NewRequest(&v1.HostAccountServiceGetOrCreateIdentityRequest{}))
	if err != nil {
		return PublicIdentity{}, err
	}
	return readPublicIdentity(toPublicResponse(response.Msg))
}

// PendingRestore is an identity restored from its recovery words that waits to be joined to a chain of its root. It holds public
// keys only.
//
//numen:api
type PendingRestore struct {
	// IsPending is false when no restore waits.
	IsPending bool
	// RootSignKey is the Ed25519 public key of the recovery signing key, 32 bytes.
	RootSignKey []byte
	// DeviceSignKey is the Ed25519 public key of the device that joins, 32 bytes.
	DeviceSignKey []byte
}

// SealData encrypts plain with a key only this plugin can derive from the account keys of this device, bound to
// context. Any device of the account opens it. Plain has at most 32 KiB. It returns ErrNoIdentity where the device
// holds none.
func (c *Client) SealData(ctx context.Context, dataContext, plain []byte) ([]byte, error) {
	if len(plain) > maxSealedData {
		return nil, errDataSize
	}
	response, err := c.rpc.SealData(ctx, connect.NewRequest(&v1.SealDataRequest{Context: dataContext, Plain: plain}))
	if err != nil {
		return nil, err
	}
	if err := readErrorCode(response.Msg.GetError()); err != nil {
		return nil, err
	}
	return response.Msg.GetSealed(), nil
}

// OpenData decrypts what SealData sealed for this plugin and the same context. It returns ErrCannotOpen for bytes
// that do not open, and ErrNoIdentity where the device holds no identity.
func (c *Client) OpenData(ctx context.Context, dataContext, sealed []byte) ([]byte, error) {
	if len(sealed) > maxSealedData+maxSealedOverhead {
		return nil, errDataSize
	}
	response, err := c.rpc.OpenData(ctx, connect.NewRequest(&v1.OpenDataRequest{Context: dataContext, Sealed: sealed}))
	if err != nil {
		return nil, err
	}
	if err := readErrorCode(response.Msg.GetError()); err != nil {
		return nil, err
	}
	return response.Msg.GetPlain(), nil
}

// GetPendingRestore returns the public keys of a restored identity that waits to be joined to a chain of its root.
func (c *Client) GetPendingRestore(ctx context.Context) (PendingRestore, error) {
	response, err := c.rpc.GetPendingRestore(ctx, connect.NewRequest(&v1.GetPendingRestoreRequest{}))
	if err != nil {
		return PendingRestore{}, err
	}
	if err := readErrorCode(response.Msg.GetError()); err != nil {
		return PendingRestore{}, err
	}
	return PendingRestore{
		IsPending:     response.Msg.GetIsPending(),
		RootSignKey:   response.Msg.GetRootSignKey(),
		DeviceSignKey: response.Msg.GetDeviceSignKey(),
	}, nil
}

// SignAsRecovery returns the signature, 64 bytes, of the recovery key of the pending restore over the message,
// made under the id of this plugin. The message has 1 to 4096 bytes. It returns ErrNoPendingRestore where no
// restore is pending.
func (c *Client) SignAsRecovery(ctx context.Context, message []byte) ([]byte, error) {
	if len(message) == 0 || len(message) > maxMessageSize {
		return nil, errMessageSize
	}
	response, err := c.rpc.SignAsRecovery(ctx, connect.NewRequest(&v1.SignAsRecoveryRequest{Message: message}))
	if err != nil {
		return nil, err
	}
	if err := readErrorCode(response.Msg.GetError()); err != nil {
		return nil, err
	}
	return response.Msg.GetSignature(), nil
}

// CompleteRestore joins the restored identity to the chain the server stores for its root: the host appends this device and starts
// a new epoch of keys. No chain, where the server has none, keeps the restored identity as it is. Either way the host then erases
// the secret of the words. It returns ErrNoPendingRestore where none is pending and ErrInvalidChain for a chain that does not
// verify, does not belong to the recovery words or is older than the chain mark of the kit; the identity stays as it was then.
func (c *Client) CompleteRestore(ctx context.Context, chain []byte) error {
	response, err := c.rpc.CompleteRestore(ctx, connect.NewRequest(&v1.CompleteRestoreRequest{Chain: chain}))
	if err != nil {
		return err
	}
	return readErrorCode(response.Msg.GetError())
}

// PutAccountDeleted tells the core that the server deleted the account of the fingerprint, as GetPublicIdentity writes it. A plugin
// calls it once the server confirmed a deletion this device asked for, or answered the restore that the account was deleted. The
// core then accepts the shorter chain of a new account of the same root. It returns ErrNoIdentity where the device holds none.
func (c *Client) PutAccountDeleted(ctx context.Context, fingerprint string) error {
	response, err := c.rpc.PutAccountDeleted(ctx, connect.NewRequest(&v1.PutAccountDeletedRequest{AccountFingerprint: fingerprint}))
	if err != nil {
		return err
	}
	return readErrorCode(response.Msg.GetError())
}

func readErrorCode(code v1.ErrorCode) error {
	switch code {
	case v1.ErrorCode_ERROR_CODE_UNSPECIFIED:
		return nil
	case v1.ErrorCode_ERROR_CODE_NO_IDENTITY:
		return ErrNoIdentity
	case v1.ErrorCode_ERROR_CODE_CANNOT_OPEN:
		return ErrCannotOpen
	case v1.ErrorCode_ERROR_CODE_NO_PENDING_RESTORE:
		return ErrNoPendingRestore
	case v1.ErrorCode_ERROR_CODE_INVALID_CHAIN:
		return ErrInvalidChain
	case v1.ErrorCode_ERROR_CODE_NO_LINK:
		return ErrNoLink
	case v1.ErrorCode_ERROR_CODE_NO_PENDING_REVOKE:
		return ErrNoPendingRevoke
	case v1.ErrorCode_ERROR_CODE_KEY_STORE_FAILED:
		return ErrKeyStore
	default:
		return fmt.Errorf("host account error: %s", code)
	}
}

// OpenSealedBox opens a box that identity.SealToAccountBox sealed to the account box key of this device, for this
// plugin and the same context. The box has at most 1 KiB. It returns ErrCannotOpen for bytes that do not open,
// and ErrNoIdentity where the device holds no identity.
func (c *Client) OpenSealedBox(ctx context.Context, boxContext, sealed []byte) ([]byte, error) {
	if len(sealed) > maxSealedBox {
		return nil, errBoxSize
	}
	response, err := c.rpc.OpenSealedBox(ctx, connect.NewRequest(&v1.OpenSealedBoxRequest{Context: boxContext, Sealed: sealed}))
	if err != nil {
		return nil, err
	}
	if err := readErrorCode(response.Msg.GetError()); err != nil {
		return nil, err
	}
	return response.Msg.GetPlain(), nil
}
