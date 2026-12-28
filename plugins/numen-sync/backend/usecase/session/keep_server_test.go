package session_test

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health/healthtest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/assembly/groups"
	serveradapter "github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/server"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/session/contact"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/session/signin"
)

type setup struct {
	isOtherName bool
	serverSkew  time.Duration
}

// signCount is the identity of a device that counts its signatures.
type signCount struct {
	*stacktest.Device
	count atomic.Int64
}

func (s *signCount) SignAsDevice(ctx context.Context, message []byte) ([]byte, error) {
	s.count.Add(1)
	return s.Device.SignAsDevice(ctx, message)
}

type kit struct {
	clock    *manualClock
	identity *signCount
	server   *stacktest.Server
	keep     *session.Keep
	signIn   *signin.SignIn
	health   *healthtest.Host
}

func newKit(t *testing.T, s setup) *kit {
	t.Helper()
	k := &kit{clock: newManualClock(stacktest.GetNow().Add(-s.serverSkew))}
	k.server = stacktest.NewServer(t, stacktest.NewClock(stacktest.GetNow()))
	address := k.server.AccountURL
	if s.isOtherName {
		address = strings.Replace(address, "127.0.0.1", "localhost", 1)
	}
	k.identity = &signCount{Device: stacktest.NewDevice(t), count: atomic.Int64{}}
	k.health = healthtest.NewHost(t)
	healthEndpoint, err := hostcall.ReadVars(k.health.BuildVars("token"))
	if err != nil {
		t.Fatal(err)
	}
	signIns := groups.Session{
		Identity: k.identity,
		Server:   serveradapter.New(serveradapter.Config{Address: address, HTTP: k.server.NewHTTP(), Now: k.clock.Now}),
		Health:   health.NewClient(healthEndpoint),
		Clock:    k.clock,
		Jitter:   stacktest.NewJitter(1),
		Report:   func(context.Context, error) {},
	}
	keep, signIn, _ := signIns.NewChoosingKeep(contact.New(), chosenSync{})
	k.keep, k.signIn = keep, signIn
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- keep.Execute(ctx) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Errorf("Keep ended with %v, want the error of its context", err)
		}
	})
	return k
}

type chosenSync struct{}

func (chosenSync) Execute(context.Context) (bool, error) { return true, nil }

func eventually(t *testing.T, what string, condition func() bool) {
	t.Helper()
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	deadline := time.After(5 * time.Second)
	for !condition() {
		select {
		case <-ticker.C:
		case <-deadline:
			t.Fatalf("timed out waiting for %s", what)
		}
	}
}

func (k *kit) item(key string) (health.Item, bool) {
	for _, item := range k.health.List() {
		if item.Key == key {
			return item, true
		}
	}
	return health.Item{}, false
}

func (k *kit) waitItem(t *testing.T, key string) health.Item {
	t.Helper()
	var found health.Item
	eventually(t, "the health item "+key, func() bool {
		item, ok := k.item(key)
		found = item
		return ok
	})
	return found
}

func TestKeep_SignsInWithTheIdentityOfTheDevice(t *testing.T) {
	k := newKit(t, setup{})

	eventually(t, "a session", func() bool { return k.signIn.GetToken() != "" })

	fingerprint, isLive := k.server.ReadSession(t, k.signIn.GetToken())
	public, err := k.identity.GetPublicIdentity(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !isLive || fingerprint != public.AccountFingerprint {
		t.Errorf("session of the account %q (live: %v), want a live session of the account of the identity", fingerprint, isLive)
	}
	if k.identity.count.Load() != 1 {
		t.Errorf("signatures made = %d, want 1", k.identity.count.Load())
	}
	if items := k.health.List(); len(items) != 0 {
		t.Errorf("health items = %+v, want none after a sign-in", items)
	}
}

func TestKeep_RefusesToSignForAServerThatNamesAnotherAudience(t *testing.T) {
	k := newKit(t, setup{isOtherName: true})

	waited := k.clock.awaitWait(t)

	item := k.waitItem(t, "sign-in-failed")
	if item.Text != "health.signInFailed" || waited != 30*time.Second {
		t.Errorf("text = %q, waited %v, want the item and 30s", item.Text, waited)
	}
	if k.identity.count.Load() != 0 {
		t.Errorf("signatures made = %d, want none for another audience", k.identity.count.Load())
	}
}

func TestKeep_RenewsTheSessionByItsServerLifetimeWhenTheClockRunsAheadOfTheServer(t *testing.T) {
	k := newKit(t, setup{serverSkew: -90 * time.Second})
	eventually(t, "a session", func() bool { return k.signIn.GetToken() != "" })

	waited := k.clock.awaitWait(t)

	if want := time.Hour - 60*time.Second; waited > want || waited < want-10*time.Second {
		t.Errorf("waited %v with the clock 90s ahead of the server, want 59m of the server lifetime less the seconds the sign-in took", waited)
	}
}

func TestKeep_SignsInAgainWhenTheServerEndedTheSession(t *testing.T) {
	k := newKit(t, setup{})
	eventually(t, "a session", func() bool { return k.signIn.GetToken() != "" })
	ended := k.signIn.GetToken()
	k.server.EndSessions()

	if err := k.keep.Refresh(t.Context(), ended); err != nil {
		t.Fatal(err)
	}

	if _, isLive := k.server.ReadSession(t, ended); isLive {
		t.Error("the session the server ended is live")
	}
	if _, isLive := k.server.ReadSession(t, k.signIn.GetToken()); !isLive || k.signIn.GetToken() == ended {
		t.Error("the keep holds no new live session")
	}
}
