package usage_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/session"
	domain "github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/usage"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/usage"
)

var errSignIn = errors.New("the sign-in failed")

// sessions gives the tokens in order, one after each Refresh, and an error once they ran out.
type sessions struct {
	tokens     []string
	refreshErr error
}

func (s *sessions) GetExistingAccess(context.Context) (session.Access, error) {
	if len(s.tokens) == 0 {
		return session.Access{}, errSignIn
	}
	return session.Access{Token: s.tokens[0], Addresses: session.Addresses{Server: "https://compute.example.org", SignInServer: ""}}, nil
}

func (s *sessions) Refresh(context.Context, string) error {
	s.tokens = s.tokens[1:]
	return s.refreshErr
}

// server answers 42 percent to the accepted token and refuses every other.
type server struct {
	accepted string
	tokens   []string
}

func (s *server) GetUsage(_ context.Context, _, token string) (domain.Usage, error) {
	s.tokens = append(s.tokens, token)
	if token != s.accepted {
		return domain.Usage{}, session.ErrUnauthenticated
	}
	return domain.Usage{Percent: 42}, nil
}

func TestGetUsageAfterARefusedToken(t *testing.T) {
	for _, one := range []struct {
		name     string
		sessions *sessions
		want     int
		wantErr  error
		wantSent []string
	}{
		{name: "the next token is taken", sessions: &sessions{tokens: []string{"ended", "live"}}, want: 42, wantSent: []string{"ended", "live"}},
		{name: "the next token is refused too", sessions: &sessions{tokens: []string{"ended", "ended-too"}}, wantErr: session.ErrUnauthenticated, wantSent: []string{"ended", "ended-too"}},
		{name: "the sign-in fails", sessions: &sessions{tokens: []string{"ended", "live"}, refreshErr: errSignIn}, wantErr: errSignIn, wantSent: []string{"ended"}},
		{name: "no session follows the sign-in", sessions: &sessions{tokens: []string{"ended"}}, wantErr: errSignIn, wantSent: []string{"ended"}},
	} {
		t.Run(one.name, func(t *testing.T) {
			remote := &server{accepted: "live"}

			read, err := usage.New(usage.Deps{Sessions: one.sessions, Server: remote}).GetUsage(t.Context())

			if read.Percent != one.want || !errors.Is(err, one.wantErr) || !slices.Equal(remote.tokens, one.wantSent) {
				t.Errorf("usage = %+v, %v after %q, want %d percent, %v after %q", read, err, remote.tokens, one.want, one.wantErr, one.wantSent)
			}
		})
	}
}
