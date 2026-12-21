package signin_test

import (
	"context"
	"crypto/ed25519"
	"errors"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/cache"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol/signintest"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/internal/adapter/datafile"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/internal/adapter/server"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/usecase/signin"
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

// everyChosen holds that the person chose to use the server for every account.
type everyChosen struct{}

func (everyChosen) IsChosen(context.Context, string) (bool, error) { return true, nil }

func (everyChosen) Choose(context.Context, string) error { return nil }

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
	return signin.New(signin.Deps{Identity: device{public: public, key: key}, Server: address, Clock: at, Choices: everyChosen{}}), remote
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
	signIn := signin.New(signin.Deps{Identity: identity, Server: address, Clock: at, Choices: everyChosen{}})
	if _, err := signIn.GetToken(t.Context()); err != nil {
		t.Fatal(err)
	}

	identity.account = "acct-b"
	token, err := signIn.GetToken(t.Context())

	if err != nil || token != "session-of-b" || remote.CountSignIns() != 2 {
		t.Errorf("token = %s, %v after %d sign-ins; want a new session for the restored identity", token, err, remote.CountSignIns())
	}
}

func TestGetToken_RenewsTheSessionAMinuteBeforeItEnds(t *testing.T) {
	t.Parallel()
	at := &clock{now: getNoon()}
	signIn, _ := newSignIn(t, at, "session-1", "session-2")
	if _, err := signIn.GetToken(t.Context()); err != nil {
		t.Fatal(err)
	}

	// The server issued the challenge at most a second after noon, so the session of an hour lasts until 12:59:59 here.
	at.now = getNoon().Add(58*time.Minute + 58*time.Second)
	kept, err := signIn.GetToken(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	at.now = getNoon().Add(58*time.Minute + 59*time.Second)
	renewed, err := signIn.GetToken(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if kept != "session-1" || renewed != "session-2" {
		t.Errorf("tokens %s at 12:58:58 and %s at 12:58:59, want session-1, then session-2", kept, renewed)
	}
}

func TestRefresh_KeepsTheSessionWhenAnotherTokenWasRejected(t *testing.T) {
	t.Parallel()
	signIn, remote := newSignIn(t, &clock{now: getNoon()}, "session-1", "session-2")
	if _, err := signIn.GetToken(t.Context()); err != nil {
		t.Fatal(err)
	}

	if err := signIn.Refresh(t.Context(), "session-of-yesterday"); err != nil {
		t.Fatal(err)
	}

	if token, err := signIn.GetToken(t.Context()); err != nil || token != "session-1" || remote.CountSignIns() != 1 {
		t.Errorf("token = %s, %v after %d sign-ins; want the session kept", token, err, remote.CountSignIns())
	}
}

func TestRefresh_SignsInAgainWhenTheSessionEndedWhateverTokenWasRejected(t *testing.T) {
	t.Parallel()
	at := &clock{now: getNoon()}
	signIn, remote := newSignIn(t, at, "session-1", "session-2")
	if _, err := signIn.GetToken(t.Context()); err != nil {
		t.Fatal(err)
	}
	at.now = at.now.Add(signintest.SessionLifetime)

	if err := signIn.Refresh(t.Context(), "session-of-yesterday"); err != nil {
		t.Fatal(err)
	}

	if remote.CountSignIns() != 2 {
		t.Errorf("%d sign-ins, want a new session once the old one ended", remote.CountSignIns())
	}
}

func newRejectingSignIn(t *testing.T, isRejected *atomic.Bool) *signin.SignIn {
	t.Helper()
	at := &clock{now: getNoon()}
	public, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	remote := signintest.NewServer(t, at.Now, func(public, message, signature []byte) bool {
		return !isRejected.Load() && ed25519.Verify(public, message, signature)
	}, "session-1")
	address := server.New(server.Config{Address: func() string { return remote.URL }, HTTP: http.DefaultClient, Now: at.Now})
	return signin.New(signin.Deps{Identity: device{public: public, key: key}, Server: address, Clock: at, Choices: everyChosen{}})
}

func TestGetToken_ReportsARejectedSignIn(t *testing.T) {
	t.Parallel()
	isRejected := &atomic.Bool{}
	isRejected.Store(true)

	token, err := newRejectingSignIn(t, isRejected).GetToken(t.Context())

	if !errors.Is(err, session.ErrUnauthenticated) || token != "" {
		t.Errorf("GetToken = %q, %v, want ErrUnauthenticated and no token", token, err)
	}
}

func TestRefresh_DropsTheRejectedSessionWhenTheSignInFails(t *testing.T) {
	t.Parallel()
	isRejected := &atomic.Bool{}
	signIn := newRejectingSignIn(t, isRejected)
	rejected, err := signIn.GetToken(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	isRejected.Store(true)

	refreshErr := signIn.Refresh(t.Context(), rejected)
	token, err := signIn.GetToken(t.Context())

	if !errors.Is(refreshErr, session.ErrUnauthenticated) {
		t.Errorf("Refresh = %v, want ErrUnauthenticated", refreshErr)
	}
	if err == nil || token != "" {
		t.Errorf("GetToken after the rejected refresh = %q, %v, want a new sign-in that fails", token, err)
	}
}

func TestGetToken_SignsInAgainAtAnotherServer(t *testing.T) {
	t.Parallel()
	at := &clock{now: getNoon()}
	public, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	accept := func(public, message, signature []byte) bool { return ed25519.Verify(public, message, signature) }
	first := signintest.NewServer(t, at.Now, accept, "session-of-the-first")
	second := signintest.NewServer(t, at.Now, accept, "session-of-the-second")
	address := &atomic.Pointer[string]{}
	address.Store(&first.URL)
	remote := server.New(server.Config{Address: func() string { return *address.Load() }, HTTP: http.DefaultClient, Now: at.Now})
	signIn := signin.New(signin.Deps{Identity: device{public: public, key: key}, Server: remote, Clock: at, Choices: everyChosen{}})
	if _, err := signIn.GetToken(t.Context()); err != nil {
		t.Fatal(err)
	}

	address.Store(&second.URL)
	token, err := signIn.GetToken(t.Context())

	if err != nil || token != "session-of-the-second" {
		t.Errorf("GetToken after the address changed = %q, %v, want the session of the second server", token, err)
	}
}

// rekeyedDevice is a device whose key a restore replaces in the same account.
type rekeyedDevice struct {
	mu     sync.Mutex
	device device
}

func (d *rekeyedDevice) GetPublicIdentity(context.Context) (session.Identity, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return session.Identity{AccountFingerprint: "acct-1", DeviceSignKey: d.device.public}, nil
}

func (d *rekeyedDevice) SignAsDevice(ctx context.Context, message []byte) ([]byte, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.device.SignAsDevice(ctx, message)
}

func newDevice(t *testing.T) device {
	t.Helper()
	public, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	return device{public: public, key: key}
}

func TestGetToken_SignsInAgainOnceTheDeviceHasAnotherKey(t *testing.T) {
	t.Parallel()
	at := &clock{now: getNoon()}
	remote := signintest.NewServer(t, at.Now, func(public, message, signature []byte) bool {
		return ed25519.Verify(public, message, signature)
	}, "session-of-the-old-key", "session-of-the-new-key")
	address := server.New(server.Config{Address: func() string { return remote.URL }, HTTP: http.DefaultClient, Now: at.Now})
	identity := &rekeyedDevice{device: newDevice(t)}
	signIn := signin.New(signin.Deps{Identity: identity, Server: address, Clock: at, Choices: everyChosen{}})
	if _, err := signIn.GetToken(t.Context()); err != nil {
		t.Fatal(err)
	}

	identity.mu.Lock()
	identity.device = newDevice(t)
	identity.mu.Unlock()
	token, err := signIn.GetToken(t.Context())

	if err != nil || token != "session-of-the-new-key" {
		t.Errorf("GetToken after the key changed = %q, %v, want the session of the new key", token, err)
	}
}

func TestDeletion_IsRecordedUntilTheNextSignIn(t *testing.T) {
	t.Parallel()
	signIn, _ := newSignIn(t, &clock{now: getNoon()}, "session-1")

	signIn.SetDeleted()

	if !signIn.IsDeleted() {
		t.Error("the account is not deleted after SetDeleted, want it deleted")
	}
}

func isClosed(watched <-chan struct{}) bool {
	select {
	case <-watched:
		return true
	default:
		return false
	}
}

func TestWatchSignIn_ClosesOnceMoreSignInsSucceededThanItWasGiven(t *testing.T) {
	t.Parallel()
	signIn, _ := newSignIn(t, &clock{now: getNoon()}, "session-1", "session-2", "session-3")
	afterNone, alsoAfterNone, afterOne := signIn.WatchSignIn(0), signIn.WatchSignIn(0), signIn.WatchSignIn(1)

	if _, err := signIn.GetToken(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !isClosed(afterNone) || !isClosed(alsoAfterNone) || isClosed(afterOne) {
		t.Fatalf("after one sign-in the watches are closed %v, %v, %v; want true, true, false", isClosed(afterNone), isClosed(alsoAfterNone), isClosed(afterOne))
	}
	if !isClosed(signIn.WatchSignIn(0)) || isClosed(signIn.WatchSignIn(1)) {
		t.Errorf("a watch after one sign-in: for 0 closed %v, for 1 closed %v; want true, false", isClosed(signIn.WatchSignIn(0)), isClosed(signIn.WatchSignIn(1)))
	}

	if err := signIn.Refresh(t.Context(), "session-1"); err != nil {
		t.Fatal(err)
	}
	if !isClosed(afterOne) || signIn.CountSignIns() != 2 {
		t.Errorf("after %d sign-ins the watch for one is closed %v, want true", signIn.CountSignIns(), isClosed(afterOne))
	}
}

// gatedServer is an account server whose first challenge waits until the test releases it.
type gatedServer struct {
	address    string
	release    chan struct{}
	asked      chan struct{}
	challenges atomic.Int32
	failSign   error
	failAsk    error
}

func (s *gatedServer) GetChallenge(ctx context.Context, _ []byte) (session.Challenge, error) {
	if s.challenges.Add(1) == 1 && s.release != nil {
		close(s.asked)
		select {
		case <-s.release:
		case <-ctx.Done():
			return session.Challenge{}, ctx.Err()
		}
	}
	if err := ctx.Err(); err != nil {
		return session.Challenge{}, err
	}
	if s.failAsk != nil {
		return session.Challenge{}, s.failAsk
	}
	return session.Challenge{ID: []byte("challenge-1"), Message: []byte("sign this"), ExpiresAt: getNoon().Add(time.Minute)}, nil
}

func (s *gatedServer) SignIn(context.Context, session.Proof) (session.Session, error) {
	if s.failSign != nil {
		return session.Session{}, s.failSign
	}
	return session.Session{Token: "session-1", ExpiresAt: getNoon().Add(time.Hour)}, nil
}

func (s *gatedServer) GetAddress() string { return s.address }

func TestGetToken_RunsOneSignInAtATime(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		remote := &gatedServer{address: "https://account.example.org", release: make(chan struct{}), asked: make(chan struct{})}
		signIn := signin.New(signin.Deps{Identity: newDevice(t), Server: remote, Clock: &clock{now: getNoon()}, Choices: everyChosen{}})
		first := make(chan error, 1)
		go func() {
			_, err := signIn.GetToken(t.Context())
			first <- err
		}()
		<-remote.asked
		second := make(chan error, 1)
		go func() {
			_, err := signIn.GetToken(t.Context())
			second <- err
		}()

		synctest.Wait()
		close(remote.release)

		if err := <-first; err != nil {
			t.Fatal(err)
		}
		if err := <-second; err != nil {
			t.Fatal(err)
		}
		if got := remote.challenges.Load(); got != 1 {
			t.Errorf("the server gave %d challenges, want one sign-in for both callers", got)
		}
	})
}

func TestGetToken_StopsWaitingForTheRunningSignInWhenTheCallerCancels(t *testing.T) {
	t.Parallel()
	remote := &gatedServer{address: "https://account.example.org", release: make(chan struct{}), asked: make(chan struct{})}
	signIn := signin.New(signin.Deps{Identity: newDevice(t), Server: remote, Clock: &clock{now: getNoon()}, Choices: everyChosen{}})
	first := make(chan error, 1)
	go func() {
		_, err := signIn.GetToken(t.Context())
		first <- err
	}()
	<-remote.asked
	left, cancel := context.WithCancel(t.Context())
	cancel()

	_, tokenErr := signIn.GetToken(left)
	refreshErr := signIn.Refresh(left, "session-1")
	close(remote.release)

	if !errors.Is(tokenErr, context.Canceled) || !errors.Is(refreshErr, context.Canceled) {
		t.Errorf("GetToken = %v, Refresh = %v, want both canceled", tokenErr, refreshErr)
	}
	select {
	case err := <-first:
		if err != nil {
			t.Errorf("the running sign-in = %v, want it to finish", err)
		}
	case <-time.After(5 * time.Second):
		t.Error("the running sign-in did not finish, want it to finish once the server answers")
	}
}

// failingDevice is a device whose identity cannot be read or cannot sign.
type failingDevice struct {
	device
	readErr error
	signErr error
}

func (d failingDevice) GetPublicIdentity(ctx context.Context) (session.Identity, error) {
	if d.readErr != nil {
		return session.Identity{}, d.readErr
	}
	return d.device.GetPublicIdentity(ctx)
}

func (d failingDevice) SignAsDevice(ctx context.Context, message []byte) ([]byte, error) {
	if d.signErr != nil {
		return nil, d.signErr
	}
	return d.device.SignAsDevice(ctx, message)
}

func TestGetToken_ReportsWhatStopsTheSignIn(t *testing.T) {
	t.Parallel()
	locked := errors.New("the keychain is locked")
	unreachable := errors.New("the server is unreachable")
	rejected := errors.New("the server rejected the sign-in")
	for name, one := range map[string]struct {
		identity failingDevice
		remote   *gatedServer
		want     error
	}{
		"an identity that cannot be read": {identity: failingDevice{device: newDevice(t), readErr: locked}, remote: &gatedServer{}, want: locked},
		"a device that cannot sign":       {identity: failingDevice{device: newDevice(t), signErr: locked}, remote: &gatedServer{}, want: locked},
		"a server with no challenge":      {identity: failingDevice{device: newDevice(t)}, remote: &gatedServer{failAsk: unreachable}, want: unreachable},
		"a rejected proof":                {identity: failingDevice{device: newDevice(t)}, remote: &gatedServer{failSign: rejected}, want: rejected},
	} {
		signIn := signin.New(signin.Deps{Identity: one.identity, Server: one.remote, Clock: &clock{now: getNoon()}, Choices: everyChosen{}})

		token, tokenErr := signIn.GetToken(t.Context())
		refreshErr := signIn.Refresh(t.Context(), "session-1")

		if !errors.Is(tokenErr, one.want) || token != "" || !errors.Is(refreshErr, one.want) {
			t.Errorf("%s: GetToken = %q, %v, Refresh = %v, want %v", name, token, tokenErr, refreshErr, one.want)
		}
	}
}

func TestGetToken_SignsInOnlyAfterThePersonChoseTheServer(t *testing.T) {
	t.Parallel()
	at := &clock{now: getNoon()}
	public, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	remote := signintest.NewServer(t, func() time.Time { return at.now }, func(public, message, signature []byte) bool {
		return ed25519.Verify(public, message, signature)
	}, "session-1")
	address := server.New(server.Config{Address: func() string { return remote.URL }, HTTP: http.DefaultClient, Now: at.Now})
	choices := datafile.New(cache.GetDataDir).GetChoices(remote.URL)
	signIn := signin.New(signin.Deps{Identity: device{public: public, key: key}, Server: address, Clock: at, Choices: choices})

	_, before := signIn.GetToken(t.Context())
	refreshed := signIn.Refresh(t.Context(), "")
	signInsBefore := remote.CountSignIns()
	if err := choices.Choose(t.Context(), "acct-1"); err != nil {
		t.Fatal(err)
	}
	token, after := signIn.GetToken(t.Context())

	if !errors.Is(before, session.ErrNotChosen) || !errors.Is(refreshed, session.ErrNotChosen) || signInsBefore != 0 {
		t.Errorf("before the choice: GetToken %v, Refresh %v, %d sign-ins; want session.ErrNotChosen and no sign-in", before, refreshed, signInsBefore)
	}
	if after != nil || token != "session-1" {
		t.Errorf("after the choice: GetToken = %s, %v; want session-1", token, after)
	}
}

// unreadableChoices are choices whose data file cannot be read.
type unreadableChoices struct{ err error }

func (c unreadableChoices) IsChosen(context.Context, string) (bool, error) { return false, c.err }

func (c unreadableChoices) Choose(context.Context, string) error { return c.err }

func TestGetToken_ReturnsTheFailureToReadTheChoiceAndSignsInNowhere(t *testing.T) {
	t.Parallel()
	at := &clock{now: getNoon()}
	public, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	remote := signintest.NewServer(t, at.Now, func(public, message, signature []byte) bool {
		return ed25519.Verify(public, message, signature)
	}, "session-1")
	address := server.New(server.Config{Address: func() string { return remote.URL }, HTTP: http.DefaultClient, Now: at.Now})
	unreadable := errors.New("the data file cannot be read")
	signIn := signin.New(signin.Deps{Identity: device{public: public, key: key}, Server: address, Clock: at, Choices: unreadableChoices{err: unreadable}})

	token, err := signIn.GetToken(t.Context())

	if !errors.Is(err, unreadable) || errors.Is(err, session.ErrNotChosen) || token != "" || remote.CountSignIns() != 0 {
		t.Errorf("GetToken = %q, %v after %d sign-ins; want the failure to read the choice and no sign-in", token, err, remote.CountSignIns())
	}
}
