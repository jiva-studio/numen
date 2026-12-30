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

func newClientOptions(address string, token func() string) connect.ClientOption {
	return connect.WithInterceptors(accountprotocol.NewVersionInterceptor(), accountprotocol.NewBearerInterceptor(getTokenFor(address, token)))
}

func getTokenFor(address string, token func() string) func() string {
	if accountprotocol.CheckServerAddress(address) != nil {
		return func() string { return "" }
	}
	return token
}

// LogHead is the stored head of one log of the account.
type LogHead struct {
	LogID   []byte
	Version uint64
	Hash    []byte
}

// AccountClient calls the account service of one server.
type AccountClient struct {
	rpc accountv1connect.AccountServiceClient
}

// NewAccountClient returns the client of the server at address. token returns the session token and is
// read again for each call; GetAccountChainByRoot needs none.
func NewAccountClient(address string, httpClient *http.Client, token func() string) *AccountClient {
	return &AccountClient{rpc: accountv1connect.NewAccountServiceClient(httpClient, address, newClientOptions(address, token))}
}

// GetAccountChain returns the stored chain of the account of the session.
func (c *AccountClient) GetAccountChain(ctx context.Context) ([]byte, error) {
	response, err := c.rpc.GetAccountChain(ctx, connect.NewRequest(&accountv1.GetAccountChainRequest{}))
	if err != nil {
		return nil, accountprotocol.ReadAccountError(err)
	}
	return response.Msg.GetChain(), nil
}

// AccountChain is what the server answers about the account of a root key: its stored chain, or that no account has the root.
// IsDeleted says that the server has no account of the root because the account was deleted.
type AccountChain struct {
	Chain     []byte
	IsFound   bool
	IsDeleted bool
}

// GetAccountChainByRoot needs no session: the signature is of accountprotocol.GetChainReadMessage with the recovery key.
func (c *AccountClient) GetAccountChainByRoot(ctx context.Context, challengeID, rootSignKey, signature []byte) (AccountChain, error) {
	response, err := c.rpc.GetAccountChainByRoot(ctx, connect.NewRequest(&accountv1.GetAccountChainByRootRequest{
		ChallengeId: challengeID, RootSignKey: rootSignKey, Signature: signature,
	}))
	if err != nil {
		return AccountChain{}, accountprotocol.ReadAccountError(err)
	}
	return AccountChain{Chain: response.Msg.GetChain(), IsFound: response.Msg.GetFound(), IsDeleted: response.Msg.GetIsDeleted()}, nil
}

// AppendChain presents a longer chain and returns the chain the server stores after the call. A chain that does not extend
// the stored one is ChainStaleError with the stored head; a revoke whose recorded log heads are not the stored ones is
// ErrRevokeBoundaryStale; a device that is not active in it is ErrWriteNotAllowed.
func (c *AccountClient) AppendChain(ctx context.Context, chain []byte) ([]byte, error) {
	response, err := c.rpc.AppendChain(ctx, connect.NewRequest(&accountv1.AppendChainRequest{Chain: chain}))
	if err != nil {
		return nil, accountprotocol.ReadAccountError(err)
	}
	return response.Msg.GetChain(), nil
}

// GetRevokeBoundaries returns the stored head of each log of the account that holds an entry signed by the device key,
// ordered by log id; none when the device signed no entry.
func (c *AccountClient) GetRevokeBoundaries(ctx context.Context, deviceSignKey []byte) ([]LogHead, error) {
	response, err := c.rpc.GetRevokeBoundaries(ctx, connect.NewRequest(&accountv1.GetRevokeBoundariesRequest{DeviceSignKey: deviceSignKey}))
	if err != nil {
		return nil, accountprotocol.ReadAccountError(err)
	}
	heads := make([]LogHead, 0, len(response.Msg.GetHeads()))
	for _, head := range response.Msg.GetHeads() {
		heads = append(heads, LogHead{LogID: head.GetLogId(), Version: head.GetVersion(), Hash: head.GetHash()})
	}
	return heads, nil
}

// EndDeviceSessions ends every session of the device with the key and has the server refuse its sign-ins. A key the
// stored chain does not list as active is ErrNoDevice, and the key of the device of the session is ErrOwnDevice.
func (c *AccountClient) EndDeviceSessions(ctx context.Context, deviceSignKey []byte) error {
	if _, err := c.rpc.EndDeviceSessions(ctx, connect.NewRequest(&accountv1.EndDeviceSessionsRequest{DeviceSignKey: deviceSignKey})); err != nil {
		return accountprotocol.ReadEndDeviceSessionsError(err)
	}
	return nil
}

// Account is what the account server holds of an account that every device of it reads. BackedUpAt is the zero time
// while the identity of the account is not backed up.
type Account struct {
	BackedUpAt time.Time
}

// GetAccount returns what the account server holds of the account of the session.
func (c *AccountClient) GetAccount(ctx context.Context) (Account, error) {
	response, err := c.rpc.GetAccount(ctx, connect.NewRequest(&accountv1.GetAccountRequest{}))
	if err != nil {
		return Account{}, accountprotocol.ReadAccountError(err)
	}
	return Account{BackedUpAt: readUnixTime(response.Msg.GetBackedUpAt())}, nil
}

// MarkBackedUp records that the identity of the account is backed up and returns the time of the first record.
func (c *AccountClient) MarkBackedUp(ctx context.Context) (time.Time, error) {
	response, err := c.rpc.MarkBackedUp(ctx, connect.NewRequest(&accountv1.MarkBackedUpRequest{}))
	if err != nil {
		return time.Time{}, accountprotocol.ReadAccountError(err)
	}
	return readUnixTime(response.Msg.GetBackedUpAt()), nil
}

// DeleteAccount deletes the account of the session; nothing restores it. signature is the signature of the device of the
// session over the message of a challenge from SignInClient.GetAccountDeleteChallenge. A deletion the server recorded and
// finishes by itself, which it answers as pending, is deleted for the caller as well: the server ended the sessions of the account.
func (c *AccountClient) DeleteAccount(ctx context.Context, challengeID, signature []byte) error {
	_, err := c.rpc.DeleteAccount(ctx, connect.NewRequest(&accountv1.DeleteAccountRequest{ChallengeId: challengeID, Signature: signature}))
	if err == nil || isDeletionPending(err) {
		return nil
	}
	return accountprotocol.ReadAccountError(err)
}

func isDeletionPending(err error) bool {
	failure, ok := errors.AsType[*connect.Error](err)
	return ok && failure.Code() == connect.CodeUnavailable && failure.Meta().Get(accountprotocol.HeaderDeletionState) == "pending"
}

// ExportAccount reads the stream of the JSON document of what the servers hold of the account of the session and
// returns the chunks joined in order.
func (c *AccountClient) ExportAccount(ctx context.Context) ([]byte, error) {
	stream, err := c.rpc.ExportAccount(ctx, connect.NewRequest(&accountv1.ExportAccountRequest{}))
	if err != nil {
		return nil, accountprotocol.ReadAccountError(err)
	}
	var document []byte
	for stream.Receive() {
		document = append(document, stream.Msg().GetData()...)
	}
	if err := stream.Err(); err != nil {
		return nil, errors.Join(accountprotocol.ReadAccountError(err), stream.Close())
	}
	return document, stream.Close()
}
