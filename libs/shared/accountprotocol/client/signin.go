// Package client is the Go client of the account server: the sign-in, account, link and subscription services. It
// reaches the network, so a use case does not import it.
package client

import (
	"context"
	"net/http"
	"time"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	accountv1 "github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1/accountv1connect"
)

// Challenge is a challenge the client has checked: its id, the bytes to sign and its expiry on the clock of the server.
type Challenge struct {
	ID        []byte
	Message   []byte
	ExpiresAt time.Time
}

// Proof is what answers a challenge: the signature over its message, with the key and the chain that
// vouch for the device.
type Proof struct {
	ChallengeID   []byte
	DeviceSignKey []byte
	Signature     []byte
	Chain         []byte
	IsReopening   bool
}

// Session is the session the server opened for a sign-in.
type Session struct {
	Token              string
	ExpiresAt          time.Time
	AccountFingerprint string
}

// SignInClient calls the sign-in service of one server.
type SignInClient struct {
	address string
	now     func() time.Time
	rpc     accountv1connect.SignInServiceClient
}

// NewSignInClient returns the client of the server at address, such as https://account.numen.md. now is the
// clock a challenge is checked against.
func NewSignInClient(address string, httpClient *http.Client, now func() time.Time) *SignInClient {
	return &SignInClient{
		address: address, now: now,
		rpc: accountv1connect.NewSignInServiceClient(httpClient, address, connect.WithInterceptors(accountprotocol.NewVersionInterceptor())),
	}
}

// GetChallenge asks for a challenge of the device key. It returns one only if it names the address of the
// client, expires near the clock and has the sizes of the protocol; any other is an error. A server of
// another version gives ErrUpdateRequired, one that is not there ErrUnreachable.
func (c *SignInClient) GetChallenge(ctx context.Context, deviceSignKey []byte) (Challenge, error) {
	return c.getChallenge(ctx, deviceSignKey, accountprotocol.GetSignInMessage)
}

// GetChainReadChallenge asks for a challenge of the root key, with the checks of GetChallenge. The message
// of the challenge is the one the recovery key signs to read the chain of its account.
func (c *SignInClient) GetChainReadChallenge(ctx context.Context, rootSignKey []byte) (Challenge, error) {
	return c.getChallenge(ctx, rootSignKey, accountprotocol.GetChainReadMessage)
}

// GetAccountDeleteChallenge runs the checks of GetChallenge. A signature over its message deletes the account and
// never signs in.
func (c *SignInClient) GetAccountDeleteChallenge(ctx context.Context, deviceSignKey []byte) (Challenge, error) {
	return c.getChallenge(ctx, deviceSignKey, accountprotocol.GetAccountDeleteMessage)
}

// MessageOf builds the bytes a key signs for a challenge of the account server, given the challenge, the key and the protocol
// version.
type MessageOf func(challenge *accountv1.GetChallengeResponse, key []byte, version uint32) []byte

// GetChallengeWithMessage runs the checks of GetChallenge and returns the challenge with the message getMessage builds,
// for a challenge another server consumes, such as the deletion of a vault on the sync server.
func (c *SignInClient) GetChallengeWithMessage(ctx context.Context, key []byte, getMessage MessageOf) (Challenge, error) {
	return c.getChallenge(ctx, key, getMessage)
}

func (c *SignInClient) getChallenge(ctx context.Context, deviceSignKey []byte, getMessage MessageOf) (Challenge, error) {
	response, err := c.rpc.GetChallenge(ctx, connect.NewRequest(&accountv1.GetChallengeRequest{DeviceSignKey: deviceSignKey}))
	if err != nil {
		return Challenge{}, accountprotocol.ReadError(err)
	}
	if err := accountprotocol.CheckChallenge(response.Msg, c.address, c.now()); err != nil {
		return Challenge{}, err
	}
	return Challenge{
		ID: response.Msg.GetChallengeId(), Message: getMessage(response.Msg, deviceSignKey, accountprotocol.Version), ExpiresAt: time.Unix(response.Msg.GetExpiresAt(), 0),
	}, nil
}

// SignIn sends the proof and returns the session the server opens. A refusal is ErrUnauthenticated.
func (c *SignInClient) SignIn(ctx context.Context, proof Proof) (Session, error) {
	response, err := c.rpc.SignIn(ctx, connect.NewRequest(&accountv1.SignInRequest{
		ChallengeId: proof.ChallengeID, DeviceSignKey: proof.DeviceSignKey, Signature: proof.Signature, Chain: proof.Chain,
		ReopenDeletedAccount: proof.IsReopening,
	}))
	if err != nil {
		return Session{}, accountprotocol.ReadError(err)
	}
	return Session{
		Token:              response.Msg.GetSessionToken(),
		ExpiresAt:          time.Unix(response.Msg.GetExpiresAt(), 0),
		AccountFingerprint: response.Msg.GetAccountFingerprint(),
	}, nil
}
