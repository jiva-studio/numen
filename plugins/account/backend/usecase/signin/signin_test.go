package signin_test

import (
	"context"
	"crypto/ed25519"
	"net/http"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol/signintest"
	"github.com/jiva-studio/numen/plugins/account/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/account/backend/internal/adapter/server"
	"github.com/jiva-studio/numen/plugins/account/backend/usecase/signin"
)

func getNoon() time.Time { return time.Date(2026, time.December, 19, 12, 0, 0, 0, time.UTC) }

type clock struct{ now time.Time }

func (c *clock) Now() time.Time { return c.now }

func (c *clock) Wait(context.Context, time.Duration) error { return nil }

// device signs the messages of the sign-in with its own key, as the host does.
type device struct {
	public ed25519.PublicKey
	key    ed25519.PrivateKey
}

func (d device) GetPublicIdentity(context.Context) (session.Identity, error) {
	return session.Identity{AccountFingerprint: "acct-1", DeviceSignKey: d.public}, nil
}

func (d device) SignAsDevice(_ context.Context, message []byte) ([]byte, error) {
	return ed25519.Sign(d.key, message), nil
}

func newSignIn(t *testing.T, at *clock, tokens ...string) (*signin.SignIn, *signintest.Server) {
	t.Helper()
	public, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	remote := signintest.NewServer(t, func() time.Time { return at.now }, func(public, message, signature []byte) bool {
		return ed25519.Verify(public, message, signature)
	}, tokens...)
	address := server.New(server.Config{Address: func() string { return remote.URL }, HTTP: http.DefaultClient, Now: at.Now})
	return signin.New(signin.Deps{Identity: device{public: public, key: key}, Server: address, Clock: at}), remote
}

func TestGetToken_SignsInOnceAndKeepsTheSessionUntilItNearlyEnds(t *testing.T) {
	t.Parallel()
	at := &clock{now: getNoon()}
	signIn, remote := newSignIn(t, at, "session-1", "session-2")

	first, err := signIn.GetToken(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	again, err := signIn.GetToken(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	at.now = at.now.Add(signintest.SessionLifetime)
	renewed, err := signIn.GetToken(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if first != "session-1" || again != "session-1" || renewed != "session-2" || remote.CountSignIns() != 2 {
		t.Errorf("tokens %s, %s, %s after %d sign-ins; want one session until it ends, then a new one", first, again, renewed, remote.CountSignIns())
	}
}

func TestRefresh_SignsInAgainForTheRefusedToken(t *testing.T) {
	t.Parallel()
	signIn, _ := newSignIn(t, &clock{now: getNoon()}, "session-1", "session-2")
	refused, err := signIn.GetToken(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if err := signIn.Refresh(t.Context(), refused); err != nil {
		t.Fatal(err)
	}

	if token, err := signIn.GetToken(t.Context()); err != nil || token != "session-2" || signIn.CountSignIns() != 2 {
		t.Errorf("token = %s, %v after %d sign-ins; want the new session", token, err, signIn.CountSignIns())
	}
}

func TestSignIn_ClearsTheDeletionOfTheAccountAndWakesTheWatchers(t *testing.T) {
	t.Parallel()
	signIn, _ := newSignIn(t, &clock{now: getNoon()}, "session-1")
	signIn.SetDeleted()
	watched := signIn.WatchSignIn(signIn.CountSignIns())

	if _, err := signIn.GetToken(t.Context()); err != nil {
		t.Fatal(err)
	}

	select {
	case <-watched:
	default:
		t.Error("the watch of the sign-in is still open, want it closed")
	}
	if signIn.IsDeleted() {
		t.Error("the account is still deleted after a sign-in, want the deletion cleared")
	}
}

// restoredDevice is a device whose identity a restore replaces.
type restoredDevice struct {
	device
	account string
}

func (d *restoredDevice) GetPublicIdentity(context.Context) (session.Identity, error) {
	return session.Identity{AccountFingerprint: d.account, DeviceSignKey: d.public}, nil
}

func TestGetToken_SignsInAgainOnceARestoreReplacedTheIdentity(t *testing.T) {
	t.Parallel()
	at := &clock{now: getNoon()}
	public, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	remote := signintest.NewServer(t, func() time.Time { return at.now }, func(public, message, signature []byte) bool {
		return ed25519.Verify(public, message, signature)
	}, "session-of-a", "session-of-b")
	address := server.New(server.Config{Address: func() string { return remote.URL }, HTTP: http.DefaultClient, Now: at.Now})
	identity := &restoredDevice{device: device{public: public, key: key}, account: "acct-a"}
	signIn := signin.New(signin.Deps{Identity: identity, Server: address, Clock: at})
	if _, err := signIn.GetToken(t.Context()); err != nil {
		t.Fatal(err)
	}

	identity.account = "acct-b"
	token, err := signIn.GetToken(t.Context())

	if err != nil || token != "session-of-b" || remote.CountSignIns() != 2 {
		t.Errorf("token = %s, %v after %d sign-ins; want a new session for the restored identity", token, err, remote.CountSignIns())
	}
}
