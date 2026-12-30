package signin_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	domain "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/session/signin"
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

// failingRecord counts the sign-ins it records, or fails to record them.
type failingRecord struct {
	signIns int
	err     error
}

func (*failingRecord) IsNewChoice(context.Context, string) (bool, error) { return true, nil }

func (r *failingRecord) RecordSignIn(context.Context, string, []byte) error {
	r.signIns++
	return r.err
}

func TestSignIn_RecordsOnlyTheSignInWhoseTokenItKeeps(t *testing.T) {
	t.Parallel()
	signing, record := &identityDroppedWhileSigning{}, &failingRecord{}
	use := signin.NewSignIn(signin.Deps{Identity: signing, Server: &numberedServer{}, Clock: wallClock{}, Record: record})
	signing.use = use

	if _, err := use.Execute(t.Context()); err != nil {
		t.Fatal(err)
	}

	if signing.signs != 2 || record.signIns != 1 {
		t.Errorf("%d sign-ins recorded of %d, want only the one after the drop", record.signIns, signing.signs)
	}
}

func TestSignIn_ASignInThatCannotBeRecordedOpensNoSession(t *testing.T) {
	t.Parallel()
	unwritable := errors.New("the data file cannot be written")
	use := signin.NewSignIn(signin.Deps{Identity: identity{}, Server: &server{}, Clock: wallClock{}, Record: &failingRecord{err: unwritable}})

	if _, err := use.Execute(t.Context()); !errors.Is(err, unwritable) || use.GetToken() != "" {
		t.Errorf("Execute = %v and token %q, want the failure and no session", err, use.GetToken())
	}
}
