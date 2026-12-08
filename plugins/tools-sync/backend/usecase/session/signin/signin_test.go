package signin_test

import (
	"context"
	"errors"
	"testing"
	"time"

	domain "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/session/signin"
)

type identity struct{}

func (identity) GetPublicIdentity(context.Context) (domain.Identity, error) {
	return domain.Identity{AccountFingerprint: "acct-1", DeviceSignKey: []byte("device"), Chain: []byte("chain")}, nil
}

func (identity) SignAsDevice(_ context.Context, message []byte) ([]byte, error) {
	return append([]byte("sig:"), message...), nil
}

type server struct{ challenges, signIns int }

func (s *server) GetChallenge(context.Context, []byte) (domain.Challenge, error) {
	s.challenges++
	return domain.Challenge{ID: []byte("id"), Message: []byte("message"), ExpiresAt: getNow().Add(time.Minute)}, nil
}

func (s *server) SignIn(context.Context, domain.Proof) (domain.Session, error) {
	s.signIns++
	return domain.Session{Token: "token", ExpiresAt: getNow().Add(10 * time.Minute), AccountFingerprint: "acct-1"}, nil
}

type wallClock struct{}

func (wallClock) Now() time.Time { return getNow() }

func (wallClock) Wait(ctx context.Context, _ time.Duration) error { return ctx.Err() }

func getNow() time.Time { return time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC) }

type choice struct {
	isChosen bool
	err      error
	calls    int
}

func (c *choice) Execute(context.Context) (bool, error) {
	c.calls++
	return c.isChosen, c.err
}

func TestSignIn_ReturnsSyncNotChosenAndAsksNoServerWhileNumenSyncIsNotChosen(t *testing.T) {
	t.Parallel()
	asked, choices := &server{}, &choice{isChosen: false}
	use := signin.NewSignIn(signin.Deps{Identity: identity{}, Server: asked, Clock: wallClock{}, Chains: nil, Choice: choices})

	_, err := use.Execute(t.Context())

	if !errors.Is(err, domain.ErrSyncNotChosen) {
		t.Errorf("Execute = %v, want ErrSyncNotChosen", err)
	}
	if asked.challenges != 0 || asked.signIns != 0 {
		t.Errorf("the server was asked for %d challenges and %d sign-ins, want none", asked.challenges, asked.signIns)
	}
	if use.GetToken() != "" {
		t.Errorf("token = %q, want none", use.GetToken())
	}
}

func TestSignIn_SignsInOnceNumenSyncIsChosen(t *testing.T) {
	t.Parallel()
	asked, choices := &server{}, &choice{isChosen: false}
	use := signin.NewSignIn(signin.Deps{Identity: identity{}, Server: asked, Clock: wallClock{}, Chains: nil, Choice: choices})
	if _, err := use.Execute(t.Context()); !errors.Is(err, domain.ErrSyncNotChosen) {
		t.Fatalf("Execute before the choice = %v, want ErrSyncNotChosen", err)
	}

	choices.isChosen = true
	current, err := use.Execute(t.Context())

	if err != nil || current.Token != "token" {
		t.Fatalf("Execute after the choice = (%+v, %v), want the session", current, err)
	}
	if asked.challenges != 1 || asked.signIns != 1 {
		t.Errorf("the server was asked for %d challenges and %d sign-ins, want one of each", asked.challenges, asked.signIns)
	}
}

func TestSignIn_ReturnsTheErrorOfTheChoiceAndAsksNoServer(t *testing.T) {
	t.Parallel()
	unreadable := errors.New("the data folder cannot be read")
	asked := &server{}
	use := signin.NewSignIn(signin.Deps{Identity: identity{}, Server: asked, Clock: wallClock{}, Chains: nil, Choice: &choice{err: unreadable}})

	if err := use.Refresh(t.Context(), ""); !errors.Is(err, unreadable) {
		t.Errorf("Refresh = %v, want the error of the choice", err)
	}
	if asked.challenges != 0 {
		t.Errorf("the server was asked for %d challenges, want none", asked.challenges)
	}
}

func TestSignIn_AsksNoChoiceOfADeviceWithoutIdentity(t *testing.T) {
	t.Parallel()
	choices := &choice{isChosen: true}
	use := signin.NewSignIn(signin.Deps{Identity: noIdentity{}, Server: &server{}, Clock: wallClock{}, Chains: nil, Choice: choices})

	if _, err := use.Execute(t.Context()); !errors.Is(err, domain.ErrNoIdentity) {
		t.Errorf("Execute = %v, want ErrNoIdentity", err)
	}
	if choices.calls != 0 {
		t.Errorf("the choice was read %d times, want none without an identity", choices.calls)
	}
}

type noIdentity struct{}

func (noIdentity) GetPublicIdentity(context.Context) (domain.Identity, error) {
	return domain.Identity{}, domain.ErrNoIdentity
}

func (noIdentity) SignAsDevice(context.Context, []byte) ([]byte, error) {
	return nil, domain.ErrNoIdentity
}
