package subscriptionwire_test

import (
	"context"
	"crypto/ed25519"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/cache"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol/signintest"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/api"
	sessiondomain "github.com/jiva-studio/numen/plugins/numen-account/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/internal/adapter/datafile"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/internal/adapter/server"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/usecase/choice"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/usecase/signin"
	usecase "github.com/jiva-studio/numen/plugins/numen-account/backend/usecase/subscription"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/wire/subscriptionwire"
)

const deviceAccount = "acct-1"

// device holds an identity and signs the messages of the sign-in with its key, as the host does.
type device struct {
	public ed25519.PublicKey
	key    ed25519.PrivateKey
}

func (d device) GetPublicIdentity(context.Context) (sessiondomain.Identity, error) {
	return sessiondomain.Identity{AccountFingerprint: deviceAccount, DeviceSignKey: d.public}, nil
}

func (d device) SignAsDevice(_ context.Context, message []byte) ([]byte, error) {
	return ed25519.Sign(d.key, message), nil
}

// accountServer is an account server that signs in and serves no subscription method, so a sign-in is the only call that
// reaches it.
type accountServer struct {
	methods *subscriptionwire.Subscription
	remote  *signintest.Server
	choices *datafile.Choices
}

func newAccountServer(t *testing.T) accountServer {
	t.Helper()
	public, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	now := func() time.Time { return time.Date(2026, time.December, 20, 12, 0, 0, 0, time.UTC) }
	remote := signintest.NewServer(t, now, func(public, message, signature []byte) bool {
		return ed25519.Verify(public, message, signature)
	}, "session-1")
	address := server.New(server.Config{Address: func() string { return remote.URL }, HTTP: http.DefaultClient, Now: now})
	own := device{public: public, key: key}
	choices := datafile.New(cache.GetDataDir).GetChoices(remote.URL)
	signIn := signin.New(signin.Deps{Identity: own, Server: address, Clock: fixedClock{now: now()}, Choices: choices})
	access := server.NewSubscriptionAccess(server.NewSubscriptionAPI(address, signIn))
	choose := choice.NewChoose(choice.Deps{Identity: own, Choices: choices, Wake: nil})
	reading, choosing := usecase.Deps{Subscriptions: access, Choose: nil}, usecase.Deps{Subscriptions: access, Choose: choose}
	methods := subscriptionwire.New(own, subscriptionwire.UseCases{
		Read: usecase.NewReadSubscription(reading), List: usecase.NewListPlans(choosing), Change: usecase.NewChangePlan(reading),
		Link: usecase.NewLinkSubscription(choosing), Unlink: usecase.NewUnlinkSubscription(reading),
	})
	return accountServer{methods: methods, remote: remote, choices: choices}
}

type fixedClock struct{ now time.Time }

func (c fixedClock) Now() time.Time { return c.now }

func (fixedClock) Wait(context.Context, time.Duration) error { return nil }

func TestGetSubscription_DoesNotSignInBeforeThePersonChoseTheServer(t *testing.T) {
	stand := newAccountServer(t)

	got, err := stand.methods.GetSubscription(t.Context(), api.GetSubscriptionRequest{})

	if err != nil || !got.HasIdentity || got.IsChosen || got.Phase != "" || stand.remote.CountSignIns() != 0 {
		t.Errorf("GetSubscription = %+v, %v after %d sign-ins; want an identity not chosen, no phase and no sign-in", got, err, stand.remote.CountSignIns())
	}
}

func TestListPlans_ChoosesTheServerAndSignsIn(t *testing.T) {
	stand := newAccountServer(t)

	if _, err := stand.methods.ListPlans(t.Context(), api.ListPlansRequest{}); errors.Is(err, sessiondomain.ErrNotChosen) {
		t.Fatalf("ListPlans = %v, want the plans asked for after the choice", err)
	}

	isChosen, err := stand.choices.IsChosen(t.Context(), deviceAccount)
	if err != nil || !isChosen || stand.remote.CountSignIns() != 1 {
		t.Errorf("after the plans opened: chosen %v, %v after %d sign-ins; want the choice and one sign-in", isChosen, err, stand.remote.CountSignIns())
	}
}
