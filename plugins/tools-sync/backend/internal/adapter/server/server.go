// Package server is the sync server, reached through the protocol library.
package server

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	syncclient "github.com/jiva-studio/numen/libs/shared/syncprotocol/client"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
)

// Config is where the server is (an address such as https://sync.numen.md), what the adapter reaches it
// with and the clock a challenge is checked against.
type Config struct {
	Address string
	HTTP    *http.Client
	Now     func() time.Time
}

// Server is the sync server at an address.
type Server struct {
	client  *syncclient.SignInClient
	account *syncclient.AccountClient
}

// New returns the server at the address of the config.
func New(cfg Config) *Server {
	return &Server{
		client:  syncclient.NewSignInClient(cfg.Address, cfg.HTTP, cfg.Now),
		account: syncclient.NewAccountClient(cfg.Address, cfg.HTTP, func() string { return "" }),
	}
}

// GetChallenge asks for a challenge. It returns one only if it names the address dialed, expires near
// the clock of this device and has the sizes of the protocol; any other is an error.
func (s *Server) GetChallenge(ctx context.Context, deviceSignKey []byte) (session.Challenge, error) {
	challenge, err := s.client.GetChallenge(ctx, deviceSignKey)
	if err != nil {
		return session.Challenge{}, readError(err)
	}
	return session.Challenge{ID: challenge.ID, Message: challenge.Message, ExpiresAt: challenge.ExpiresAt}, nil
}

// SignIn sends the proof and returns the session the server gives.
func (s *Server) SignIn(ctx context.Context, proof session.Proof) (session.Session, error) {
	opened, err := s.client.SignIn(ctx, syncclient.Proof{
		ChallengeID: proof.ChallengeID, DeviceSignKey: proof.DeviceSignKey, Signature: proof.Signature, Chain: proof.Chain,
	})
	if err != nil {
		return session.Session{}, readError(err)
	}
	return session.Session{Token: opened.Token, ExpiresAt: opened.ExpiresAt, AccountFingerprint: opened.AccountFingerprint}, nil
}

func readError(err error) error {
	if revoked, ok := errors.AsType[syncprotocol.DeviceRevokedError](err); ok {
		return session.DeviceRevokedError{Chain: revoked.Chain, Cause: err}
	}
	if stale, ok := errors.AsType[syncprotocol.ChainStaleError](err); ok {
		return session.ChainStaleError{Head: stale.Head, Cause: err}
	}
	if limited, ok := errors.AsType[syncprotocol.RateLimitedError](err); ok {
		return session.RateLimitedError{RetryAfter: limited.RetryAfter, Cause: err}
	}
	for _, item := range []struct{ wire, domain error }{
		{syncprotocol.ErrUpdateRequired, session.ErrUpdateRequired},
		{syncprotocol.ErrUnauthenticated, session.ErrUnauthenticated},
		{syncprotocol.ErrUnreachable, session.ErrUnreachable},
		{syncprotocol.ErrInsecureAddress, session.ErrInsecureAddress},
		{syncprotocol.ErrRateLimited, session.ErrRateLimited},
	} {
		if errors.Is(err, item.wire) {
			return refusal{error: err, kind: item.domain}
		}
	}
	return err
}

// refusal reads as its kind and keeps the error of the protocol, which holds the answer of the server.
type refusal struct {
	error
	kind error
}

func (r refusal) Is(target error) bool { return target == r.kind }
func (r refusal) Unwrap() error        { return r.error }

// GetChainReadChallenge asks for a challenge of the root key, with the checks of GetChallenge. Its message is the
// one the recovery key signs to read the chain of its account.
func (s *Server) GetChainReadChallenge(ctx context.Context, rootSignKey []byte) (session.Challenge, error) {
	challenge, err := s.client.GetChainReadChallenge(ctx, rootSignKey)
	if err != nil {
		return session.Challenge{}, readError(err)
	}
	return session.Challenge{ID: challenge.ID, Message: challenge.Message, ExpiresAt: challenge.ExpiresAt}, nil
}

// GetAccountChainByRoot returns the chain the server stores for the account of the root key, and false when it
// has no such account.
func (s *Server) GetAccountChainByRoot(ctx context.Context, challengeID, rootSignKey, signature []byte) ([]byte, bool, error) {
	chain, found, err := s.account.GetAccountChainByRoot(ctx, challengeID, rootSignKey, signature)
	return chain, found, readError(err)
}

// GetAccountDeleteChallenge runs the checks of GetChallenge. A signature over its message deletes the account and
// never signs in.
func (s *Server) GetAccountDeleteChallenge(ctx context.Context, deviceSignKey []byte) (session.Challenge, error) {
	challenge, err := s.client.GetAccountDeleteChallenge(ctx, deviceSignKey)
	if err != nil {
		return session.Challenge{}, readError(err)
	}
	return session.Challenge{ID: challenge.ID, Message: challenge.Message, ExpiresAt: challenge.ExpiresAt}, nil
}

// GetVaultDeleteChallenge runs the checks of GetChallenge. A signature over its message deletes the vault and nothing
// else.
func (s *Server) GetVaultDeleteChallenge(ctx context.Context, deviceSignKey, vaultID []byte) (session.Challenge, error) {
	challenge, err := s.client.GetVaultDeleteChallenge(ctx, deviceSignKey, vaultID)
	if err != nil {
		return session.Challenge{}, readError(err)
	}
	return session.Challenge{ID: challenge.ID, Message: challenge.Message, ExpiresAt: challenge.ExpiresAt}, nil
}
