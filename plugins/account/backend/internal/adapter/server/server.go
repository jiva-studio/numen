// Package server is the account server at the address of the setting server, reached through the protocol library. A
// call that needs a session takes the token of the sign-in of Numen Account, and a call the server refuses for want of a
// session signs in again once.
package server

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	accountclient "github.com/jiva-studio/numen/libs/shared/accountprotocol/client"
	"github.com/jiva-studio/numen/plugins/account/backend/domain/session"
)

// Sessions gives the token of a session and signs in again after the server refused a token.
type Sessions interface {
	GetToken(ctx context.Context) (string, error)
	Refresh(ctx context.Context, failed string) error
}

// Config is where the server is, what reaches it and the clock a challenge is checked against. Address is read at each
// call, so a change of the setting takes effect at the next call.
type Config struct {
	Address func() string
	HTTP    *http.Client
	Now     func() time.Time
}

// Server is the account server at the address of the config.
type Server struct {
	cfg Config
}

// New returns the server of the config.
func New(cfg Config) *Server { return &Server{cfg: cfg} }

// GetAddress returns the address of the server the calls go to.
func (s *Server) GetAddress() string { return s.cfg.Address() }

func (s *Server) getAddress() (string, error) {
	address := s.cfg.Address()
	if address == "" {
		return "", session.ErrNoServer
	}
	if err := accountprotocol.CheckServerAddress(address); err != nil {
		return "", errors.Join(session.ErrInsecureAddress, err)
	}
	return address, nil
}

func (s *Server) getRPC() *http.Client {
	// gomutants:disable-next-line BRANCH_IF reason="a nil client fails the call either way: the nil client returned here panics in net/http as the copy below does"
	if s.cfg.HTTP == nil {
		return nil
	}
	rpc := *s.cfg.HTTP
	rpc.Transport = accountclient.BusyTransport{Next: s.cfg.HTTP.Transport}
	return &rpc
}

func (s *Server) newSignInClient() (*accountclient.SignInClient, error) {
	address, err := s.getAddress()
	if err != nil {
		return nil, err
	}
	return accountclient.NewSignInClient(address, s.getRPC(), s.cfg.Now), nil
}

// GetChallenge asks for a challenge of the device key. It returns one only if it names the address dialed, expires
// near the clock of this device and has the sizes of the protocol.
func (s *Server) GetChallenge(ctx context.Context, deviceSignKey []byte) (session.Challenge, error) {
	client, err := s.newSignInClient()
	if err != nil {
		return session.Challenge{}, err
	}
	challenge, err := client.GetChallenge(ctx, deviceSignKey)
	return readChallenge(challenge, err)
}

// GetChainReadChallenge asks for a challenge of the root key, with the checks of GetChallenge. The recovery key signs
// its message to read the chain of its account.
func (s *Server) GetChainReadChallenge(ctx context.Context, rootSignKey []byte) (session.Challenge, error) {
	client, err := s.newSignInClient()
	if err != nil {
		return session.Challenge{}, err
	}
	challenge, err := client.GetChainReadChallenge(ctx, rootSignKey)
	return readChallenge(challenge, err)
}

// GetAccountDeleteChallenge runs the checks of GetChallenge. A signature over its message deletes the account and never
// signs in.
func (s *Server) GetAccountDeleteChallenge(ctx context.Context, deviceSignKey []byte) (session.Challenge, error) {
	client, err := s.newSignInClient()
	if err != nil {
		return session.Challenge{}, err
	}
	challenge, err := client.GetAccountDeleteChallenge(ctx, deviceSignKey)
	return readChallenge(challenge, err)
}

func readChallenge(challenge accountclient.Challenge, err error) (session.Challenge, error) {
	if err != nil {
		return session.Challenge{}, readError(err)
	}
	return session.Challenge{ID: challenge.ID, Message: challenge.Message, ExpiresAt: challenge.ExpiresAt}, nil
}

// SignIn sends the proof and returns the session the server gives.
func (s *Server) SignIn(ctx context.Context, proof session.Proof) (session.Session, error) {
	client, err := s.newSignInClient()
	if err != nil {
		return session.Session{}, err
	}
	opened, err := client.SignIn(ctx, accountclient.Proof{
		ChallengeID: proof.ChallengeID, DeviceSignKey: proof.DeviceSignKey, Signature: proof.Signature, Chain: proof.Chain,
	})
	if err != nil {
		return session.Session{}, readError(err)
	}
	return session.Session{Token: opened.Token, ExpiresAt: opened.ExpiresAt}, nil
}

// GetAccountChainByRoot returns the chain the server stores for the account of the root key, and false when it has no
// such account.
func (s *Server) GetAccountChainByRoot(ctx context.Context, challengeID, rootSignKey, signature []byte) ([]byte, bool, error) {
	address, err := s.getAddress()
	if err != nil {
		return nil, false, err
	}
	chain, found, err := accountclient.NewAccountClient(address, s.getRPC(), func() string { return "" }).GetAccountChainByRoot(ctx, challengeID, rootSignKey, signature)
	return chain, found, readError(err)
}

// IsSameAddress compares the normalized addresses of two servers.
func IsSameAddress(a, b string) bool { return accountprotocol.IsSameAddress(a, b) }
