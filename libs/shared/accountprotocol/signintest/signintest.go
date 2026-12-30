// Package signintest is the sign-in service of an account server for the tests of a client that signs in: it gives
// challenges as the server does, opens a session only for a signature its verifier accepts, hands out the
// tokens it is given, and refuses the sign-ins to an account that was deleted.
package signintest

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	accountv1 "github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1/accountv1connect"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
)

const (
	challengeLifetime = 60 * time.Second
	// SessionLifetime is how long a session the server opens lasts.
	SessionLifetime = time.Hour
)

// Verify reports whether signature is a signature of the device key over the message a client signs to sign in.
type Verify func(deviceSignKey, message, signature []byte) bool

// Server is a running sign-in service. URL is its address.
type Server struct {
	accountv1connect.UnimplementedSignInServiceHandler

	URL string

	verify Verify
	now    func() time.Time

	mu         sync.Mutex
	tokens     []string
	challenges map[string]*accountv1.GetChallengeResponse
	signIns    int
	issued     uint64
	limitedFor time.Duration
	isDeleted  bool
	reopenings int
}

// NewServer starts a service that opens sessions with the tokens in order, the last one again once they run out,
// for the signatures verify accepts, and stops it when the test ends. Challenges and sessions count from now.
func NewServer(tb testing.TB, now func() time.Time, verify Verify, tokens ...string) *Server {
	tb.Helper()
	if len(tokens) == 0 {
		tb.Fatal("signintest: a server needs a token to hand out")
	}
	s := &Server{verify: verify, now: now, tokens: tokens, challenges: map[string]*accountv1.GetChallengeResponse{}}
	mux := http.NewServeMux()
	mux.Handle(accountv1connect.NewSignInServiceHandler(s))
	web := httptest.NewServer(mux)
	tb.Cleanup(web.Close)
	s.URL = web.URL
	return s
}

// CountSignIns returns how many sessions the service opened.
func (s *Server) CountSignIns() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.signIns
}

// LimitChallenges refuses every challenge from now on as over the rate limit of the server, naming the wait retryAfter, as
// the account server does; a zero wait gives challenges again.
func (s *Server) LimitChallenges(retryAfter time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.limitedFor = retryAfter
}

// DeleteAccount deletes the account of the service: a sign-in is refused with accountprotocol.ErrAccountDeleted until one says
// that the person opens the account again.
func (s *Server) DeleteAccount() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.isDeleted = true
}

// CountReopenings returns how many sign-ins opened a deleted account again.
func (s *Server) CountReopenings() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.reopenings
}

// GetChallenge gives a challenge for the key, valid for a minute, that names the address of the service, unless
// LimitChallenges refuses it.
func (s *Server) GetChallenge(_ context.Context, req *connect.Request[accountv1.GetChallengeRequest]) (*connect.Response[accountv1.GetChallengeResponse], error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.limitedFor > 0 {
		return nil, newRateLimitedError(s.limitedFor)
	}
	s.issued++
	seed := sha256.Sum256(binary.BigEndian.AppendUint64(req.Msg.GetDeviceSignKey(), s.issued))
	challenge := &accountv1.GetChallengeResponse{
		ChallengeId: seed[:16], Nonce: seed[:], ExpiresAt: s.now().Add(challengeLifetime).Unix(), Audience: s.URL,
	}
	s.challenges[string(challenge.GetChallengeId())] = challenge
	return connect.NewResponse(challenge), nil
}

// SignIn opens a session for a challenge it gave, once, before the challenge expires, signed as verify accepts.
func (s *Server) SignIn(_ context.Context, req *connect.Request[accountv1.SignInRequest]) (*connect.Response[accountv1.SignInResponse], error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	challenge, isIssued := s.challenges[string(req.Msg.GetChallengeId())]
	delete(s.challenges, string(req.Msg.GetChallengeId()))
	key := req.Msg.GetDeviceSignKey()
	if !isIssued || !s.now().Before(time.Unix(challenge.GetExpiresAt(), 0)) || !s.verify(key, accountprotocol.GetSignInMessage(challenge, key, accountprotocol.Version), req.Msg.GetSignature()) {
		return nil, connect.NewError(connect.CodeUnauthenticated, errors.New("the sign-in failed"))
	}
	if s.isDeleted {
		if !req.Msg.GetReopenDeletedAccount() {
			return nil, newAccountDeletedError()
		}
		s.isDeleted = false
		s.reopenings++
	}
	token := s.tokens[min(s.signIns, len(s.tokens)-1)]
	s.signIns++
	return connect.NewResponse(&accountv1.SignInResponse{SessionToken: token, ExpiresAt: s.now().Add(SessionLifetime).Unix()}), nil
}

func newAccountDeletedError() error {
	failure := connect.NewError(connect.CodeUnauthenticated, errors.New("the account was deleted"))
	if detail, err := connect.NewErrorDetail(&accountv1.AccountDeleted{}); err == nil {
		failure.AddDetail(detail)
	}
	return failure
}

func newRateLimitedError(wait time.Duration) error {
	failure := connect.NewError(connect.CodeResourceExhausted, errors.New("too many requests"))
	if detail, err := connect.NewErrorDetail(&accountv1.RateLimited{RetryAfterSeconds: checkedint.ClampUint32(int(wait / time.Second))}); err == nil {
		failure.AddDetail(detail)
	}
	return failure
}
