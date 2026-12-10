package signin_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	domain "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/session/signin"
)

// numberedServer gives each sign-in a token of its own.
type numberedServer struct{ signIns int }

func (s *numberedServer) GetChallenge(context.Context, []byte) (domain.Challenge, error) {
	return domain.Challenge{ID: []byte("id"), Message: []byte("message"), ExpiresAt: getNow().Add(time.Minute)}, nil
}

func (s *numberedServer) SignIn(context.Context, domain.Proof) (domain.Session, error) {
	s.signIns++
	return domain.Session{Token: fmt.Sprintf("token-%d", s.signIns), ExpiresAt: getNow().Add(10 * time.Minute)}, nil
}

// identityDroppedWhileSigning is an identity the person deletes while the first sign-in signs the challenge.
type identityDroppedWhileSigning struct {
	use   *signin.SignIn
	signs int
}

func (i *identityDroppedWhileSigning) GetPublicIdentity(context.Context) (domain.Identity, error) {
	return domain.Identity{AccountFingerprint: "acct-1", DeviceSignKey: []byte("device"), Chain: []byte("chain")}, nil
}

func (i *identityDroppedWhileSigning) SignAsDevice(_ context.Context, message []byte) ([]byte, error) {
	i.signs++
	if i.signs == 1 {
		i.use.DropAccount()
	}
	return append([]byte("sig:"), message...), nil
}

func TestSignIn_DropAccountDropsTheToken(t *testing.T) {
	t.Parallel()
	use := signin.NewSignIn(signin.Deps{Identity: identity{}, Server: &server{}, Clock: wallClock{}, Chains: nil, Choice: nil})
	if _, err := use.Execute(t.Context()); err != nil {
		t.Fatal(err)
	}

	use.DropAccount()

	if token := use.GetToken(); token != "" {
		t.Errorf("token = %q after the account was dropped, want none", token)
	}
}

func TestSignIn_DoesNotKeepTheTokenOfASignInThatRanWhileTheAccountWasDropped(t *testing.T) {
	t.Parallel()
	asked, signing := &numberedServer{}, &identityDroppedWhileSigning{}
	use := signin.NewSignIn(signin.Deps{Identity: signing, Server: asked, Clock: wallClock{}, Chains: nil, Choice: nil})
	signing.use = use

	current, err := use.Execute(t.Context())

	if err != nil || current.Token != "token-2" || use.GetToken() != "token-2" {
		t.Errorf("Execute = (%q, %v) and token %q, want the session of the sign-in after the drop", current.Token, err, use.GetToken())
	}
}
