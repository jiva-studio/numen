// Package syncsignin is the sign-in server, reached through the client of the sync protocol.
package syncsignin

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	syncclient "github.com/jiva-studio/numen/libs/shared/syncprotocol/client"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/domain/session"
)

// Server is the sign-in server at the address a setting holds.
type Server struct {
	address func() string
	http    *http.Client
	now     func() time.Time
}

// New returns the sign-in server at the address address returns at each call, reached with httpClient. now is the
// clock a challenge is checked against.
func New(address func() string, httpClient *http.Client, now func() time.Time) *Server {
	return &Server{address: address, http: httpClient, now: now}
}

// GetChallenge asks for a challenge. It returns one only if it names the address dialed, expires near the clock
// of this machine and has the sizes of the protocol.
func (s *Server) GetChallenge(ctx context.Context, deviceSignKey []byte) (session.Challenge, error) {
	client, err := s.getClient()
	if err != nil {
		return session.Challenge{}, err
	}
	challenge, err := client.GetChallenge(ctx, deviceSignKey)
	if err != nil {
		return session.Challenge{}, readError(err)
	}
	return session.Challenge{ID: challenge.ID, Message: challenge.Message, ExpiresAt: challenge.ExpiresAt}, nil
}

// SignIn sends the proof and returns the session the server opens.
func (s *Server) SignIn(ctx context.Context, proof session.Proof) (session.Session, error) {
	client, err := s.getClient()
	if err != nil {
		return session.Session{}, err
	}
	opened, err := client.SignIn(ctx, syncclient.Proof{
		ChallengeID: proof.ChallengeID, DeviceSignKey: proof.DeviceSignKey, Signature: proof.Signature, Chain: proof.Chain,
	})
	if err != nil {
		return session.Session{}, readError(err)
	}
	return session.Session{Token: opened.Token, ExpiresAt: opened.ExpiresAt}, nil
}

func (s *Server) getClient() (*syncclient.SignInClient, error) {
	address := s.address()
	if err := syncprotocol.CheckServerAddress(address); err != nil {
		return nil, errors.Join(session.ErrInsecureAddress, err)
	}
	return syncclient.NewSignInClient(address, s.http, s.now), nil
}

func readError(err error) error {
	for _, item := range []struct{ wire, domain error }{
		{syncprotocol.ErrUpdateRequired, session.ErrUpdateRequired},
		{syncprotocol.ErrUnauthenticated, session.ErrUnauthenticated},
		{syncprotocol.ErrUnreachable, session.ErrUnreachable},
	} {
		if errors.Is(err, item.wire) {
			return errors.Join(item.domain, err)
		}
	}
	return err
}
