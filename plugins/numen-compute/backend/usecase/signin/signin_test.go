package signin_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/signin"
)

func getStart() time.Time { return time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC) }

type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// identity is the identity of the host: an account that exists, none, or a failure. A call of GetOrCreateIdentity
// makes the account where there is none.
type identity struct {
	mu      sync.Mutex
	account string
	err     error
	creates int
}

func newIdentity() *identity { return &identity{account: "1111 2222"} }

func getDeviceKey() []byte { return bytes.Repeat([]byte{7}, 32) }

func (i *identity) GetPublicIdentity(context.Context) (session.Identity, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.read()
}

func (i *identity) GetOrCreateIdentity(context.Context) (session.Identity, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.err == nil && i.account == "" {
		i.creates++
		i.account = "3333 4444"
	}
	return i.read()
}

func (i *identity) read() (session.Identity, error) {
	if i.err != nil {
		return session.Identity{}, i.err
	}
	if i.account == "" {
		return session.Identity{}, session.ErrNoIdentity
	}
	return session.Identity{AccountFingerprint: i.account, DeviceSignKey: getDeviceKey(), Chain: []byte("chain")}, nil
}

func (i *identity) setAccount(account string) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.account = account
}

func (i *identity) countCreates() int {
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.creates
}

func (*identity) SignAsDevice(_ context.Context, message []byte) ([]byte, error) {
	return append([]byte("signed:"), message...), nil
}

// server opens sessions of an hour on its own clock, which runs skew ahead of the clock of the device.
type server struct {
	clock *clock
	skew  time.Duration

	mu      sync.Mutex
	signIns int
	proofs  []session.Proof
}

func (s *server) GetChallenge(context.Context, []byte) (session.Challenge, error) {
	return session.Challenge{ID: []byte("challenge"), Message: []byte("sign me"), ExpiresAt: s.clock.Now().Add(s.skew + time.Minute)}, nil
}

func (s *server) SignIn(_ context.Context, proof session.Proof) (session.Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.signIns++
	s.proofs = append(s.proofs, proof)
	return session.Session{Token: fmt.Sprintf("session-%d", s.signIns), ExpiresAt: s.clock.Now().Add(s.skew + time.Hour)}, nil
}

func (s *server) countSignIns() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.signIns
}

// settings hold the server addresses until a test changes them.
type settings struct{ addresses session.Addresses }

func (s *settings) GetAddresses() session.Addresses { return s.addresses }

func newSettings() *settings {
	return &settings{addresses: session.Addresses{Server: "https://compute.example.org", SignInServer: "https://account.example.org"}}
}

func newSignIn(skew time.Duration) (*signin.SignIn, *clock, *server) {
	return newSignInWithSettings(skew, newSettings())
}

func newSignInWithSettings(skew time.Duration, servers *settings) (*signin.SignIn, *clock, *server) {
	machine := &clock{now: getStart()}
	remote := &server{clock: machine, skew: skew}
	return signin.New(signin.Deps{Identity: newIdentity(), Server: remote, Clock: machine, Servers: servers}), machine, remote
}

func getAccessToken(ctx context.Context, sessions *signin.SignIn) (string, error) {
	access, err := sessions.GetAccess(ctx)
	return access.Token, err
}

func getLiveAccessToken(ctx context.Context, sessions *signin.SignIn) (string, error) {
	access, err := sessions.GetLiveAccess(ctx)
	return access.Token, err
}

func getToken(t *testing.T, sessions *signin.SignIn) string {
	t.Helper()
	token, err := getAccessToken(t.Context(), sessions)
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func TestGetAccessSignsInOnceWithTheSignedChallengeAndKeepsTheSession(t *testing.T) {
	sessions, _, remote := newSignIn(0)

	first, err := getAccessToken(t.Context(), sessions)
	if err != nil {
		t.Fatal(err)
	}
	second, err := getAccessToken(t.Context(), sessions)

	if err != nil || first != "session-1" || second != "session-1" || remote.countSignIns() != 1 {
		t.Errorf("tokens %q and %q, %v, after %d sign-ins, want session-1 twice after one", first, second, err, remote.countSignIns())
	}
	proof := remote.proofs[0]
	if string(proof.Signature) != "signed:sign me" || !bytes.Equal(proof.DeviceSignKey, getDeviceKey()) || string(proof.Chain) != "chain" {
		t.Errorf("proof = %+v, want the signed message, the key and the chain", proof)
	}
}

func TestGetAccessRenewsTheSessionAMinuteBeforeItEnds(t *testing.T) {
	for name, skew := range map[string]time.Duration{"same clocks": 0, "server an hour ahead": time.Hour, "server ten minutes behind": -10 * time.Minute} {
		t.Run(name, func(t *testing.T) {
			sessions, machine, _ := newSignIn(skew)
			if _, err := getAccessToken(t.Context(), sessions); err != nil {
				t.Fatal(err)
			}

			// The session counts from the latest moment the server could have issued the challenge, a second after
			// the device asked: it ends 59:59 after the sign-in on the clock of the device.
			machine.advance(time.Hour - time.Minute - 2*time.Second)
			kept := getToken(t, sessions)
			machine.advance(time.Second)
			renewed, err := getAccessToken(t.Context(), sessions)

			if kept != "session-1" || renewed != "session-2" || err != nil {
				t.Errorf("tokens %q then %q, %v, want session-1 until a minute before the end, then session-2", kept, renewed, err)
			}
		})
	}
}

func TestRefreshSignsInAgainAfterTheFailedTokenOnly(t *testing.T) {
	sessions, _, remote := newSignIn(0)
	failed := getToken(t, sessions)

	if err := sessions.Refresh(t.Context(), failed); err != nil {
		t.Fatal(err)
	}
	if err := sessions.Refresh(t.Context(), failed); err != nil {
		t.Fatal(err)
	}
	token := getToken(t, sessions)

	if token != "session-2" || remote.countSignIns() != 2 {
		t.Errorf("token %q after %d sign-ins, want session-2 after two: a second refresh of the same token signs in no more", token, remote.countSignIns())
	}
}

func newSignInOver(host *identity) (*signin.SignIn, *server) {
	machine := &clock{now: getStart()}
	remote := &server{clock: machine}
	return signin.New(signin.Deps{Identity: host, Server: remote, Clock: machine, Servers: newSettings()}), remote
}

func TestGetLiveAccessWithoutIdentityReturnsNoTokenAndCreatesNone(t *testing.T) {
	host := &identity{}
	sessions, remote := newSignInOver(host)

	token, err := getLiveAccessToken(t.Context(), sessions)

	if err != nil || token != "" || remote.countSignIns() != 0 || host.countCreates() != 0 {
		t.Errorf("token %q, %v, %d sign-ins, %d identities made; want no token, no call of the server and no identity",
			token, err, remote.countSignIns(), host.countCreates())
	}
}

func TestGetExistingAccessWithoutIdentityIsErrNoIdentityAndCreatesNone(t *testing.T) {
	host := &identity{}
	sessions, remote := newSignInOver(host)

	_, err := sessions.GetExistingAccess(t.Context())

	if !errors.Is(err, session.ErrNoIdentity) || remote.countSignIns() != 0 || host.countCreates() != 0 {
		t.Errorf("%v, %d sign-ins, %d identities made; want ErrNoIdentity, no call of the server and no identity", err, remote.countSignIns(), host.countCreates())
	}
}

func TestGetExistingAccessSignsInWithTheIdentityOnceForItsLifetime(t *testing.T) {
	sessions, remote := newSignInOver(newIdentity())

	first, firstErr := sessions.GetExistingAccess(t.Context())
	second, secondErr := sessions.GetExistingAccess(t.Context())

	if firstErr != nil || secondErr != nil || first.Token != "session-1" || second.Token != "session-1" || remote.countSignIns() != 1 {
		t.Errorf("tokens %q (%v) and %q (%v) after %d sign-ins, want session-1 twice after one", first.Token, firstErr, second.Token, secondErr, remote.countSignIns())
	}
}

func TestGetAccessCreatesTheIdentityOfADeviceWithoutOneAndSignsIn(t *testing.T) {
	host := &identity{}
	sessions, remote := newSignInOver(host)

	token, err := getAccessToken(t.Context(), sessions)

	if err != nil || token != "session-1" || host.countCreates() != 1 || remote.countSignIns() != 1 {
		t.Errorf("token %q, %v, %d identities made, %d sign-ins; want session-1 after one identity and one sign-in",
			token, err, host.countCreates(), remote.countSignIns())
	}
}

func TestGetAccessReturnsTheFailureOfTheKeyStoreAndKeepsNoSession(t *testing.T) {
	failure := errors.New("the key store failed")
	host := &identity{err: failure}
	sessions, remote := newSignInOver(host)

	token, err := getAccessToken(t.Context(), sessions)

	if !errors.Is(err, failure) || token != "" || remote.countSignIns() != 0 {
		t.Errorf("token %q, %v, %d sign-ins; want the failure and no call of the server", token, err, remote.countSignIns())
	}
}

func TestASessionIsNotUsedAfterTheIdentityOfTheDeviceChanged(t *testing.T) {
	host := newIdentity()
	sessions, remote := newSignInOver(host)
	first := getToken(t, sessions)

	host.setAccount("5555 6666")
	second := getToken(t, sessions)

	if first != "session-1" || second != "session-2" || remote.countSignIns() != 2 {
		t.Errorf("tokens %q then %q after %d sign-ins, want a new sign-in for the other identity", first, second, remote.countSignIns())
	}
}

func TestASessionIsDroppedOnceTheDeviceHasNoIdentity(t *testing.T) {
	host := newIdentity()
	sessions, remote := newSignInOver(host)
	getToken(t, sessions)

	host.setAccount("")
	token, err := getLiveAccessToken(t.Context(), sessions)

	if err != nil || token != "" || remote.countSignIns() != 1 {
		t.Errorf("token %q, %v after %d sign-ins; want no token and no session of the identity that is gone", token, err, remote.countSignIns())
	}
}

func TestGetLiveAccessReturnsNoTokenAfterTheIdentityOfTheDeviceChanged(t *testing.T) {
	host := newIdentity()
	sessions, remote := newSignInOver(host)
	getToken(t, sessions)

	host.setAccount("5555 6666")
	token, err := getLiveAccessToken(t.Context(), sessions)

	if err != nil || token != "" || remote.countSignIns() != 1 {
		t.Errorf("token %q, %v after %d sign-ins; want no token for the other identity and no sign-in", token, err, remote.countSignIns())
	}
}

func TestCallersOfTheSameMomentShareOneSignIn(t *testing.T) {
	sessions, _, remote := newSignIn(0)
	var group sync.WaitGroup
	for range 8 {
		group.Go(func() {
			if _, err := getAccessToken(t.Context(), sessions); err != nil {
				t.Error(err)
			}
		})
	}
	group.Wait()

	if remote.countSignIns() != 1 {
		t.Errorf("%d sign-ins, want one", remote.countSignIns())
	}
}

func TestASessionIsNotUsedForServerAddressesItWasNotOpenedFor(t *testing.T) {
	for name, changed := range map[string]session.Addresses{
		"another Compute server": {Server: "https://elsewhere.example.org", SignInServer: "https://account.example.org"},
		"another sign-in server": {Server: "https://compute.example.org", SignInServer: "https://elsewhere.example.org"},
	} {
		t.Run(name, func(t *testing.T) {
			servers := newSettings()
			sessions, _, remote := newSignInWithSettings(0, servers)
			first := getToken(t, sessions)

			servers.addresses = changed
			second := getToken(t, sessions)

			if first != "session-1" || second != "session-2" || remote.countSignIns() != 2 {
				t.Errorf("tokens %q then %q after %d sign-ins, want a new sign-in for the new addresses", first, second, remote.countSignIns())
			}
		})
	}
}

func TestGetLiveAccessReturnsNoTokenAndSignsNotInWithoutASession(t *testing.T) {
	sessions, _, remote := newSignIn(0)

	token, err := getLiveAccessToken(t.Context(), sessions)

	if err != nil || token != "" || remote.countSignIns() != 0 {
		t.Errorf("token %q, %v after %d sign-ins, want no token and no sign-in", token, err, remote.countSignIns())
	}
}

func TestGetLiveAccessReturnsTheTokenOfTheLiveSessionUntilItEnds(t *testing.T) {
	sessions, machine, remote := newSignIn(0)
	opened := getToken(t, sessions)

	live, err := getLiveAccessToken(t.Context(), sessions)
	if err != nil {
		t.Fatal(err)
	}
	machine.advance(time.Hour)
	ended, err := getLiveAccessToken(t.Context(), sessions)

	if live != opened || ended != "" || err != nil || remote.countSignIns() != 1 {
		t.Errorf("tokens %q then %q, %v after %d sign-ins, want %q while it lives, then none and no new sign-in", live, ended, err, remote.countSignIns(), opened)
	}
}

func TestGetLiveAccessReturnsNoTokenForServerAddressesTheSessionWasNotOpenedFor(t *testing.T) {
	servers := newSettings()
	sessions, _, _ := newSignInWithSettings(0, servers)
	getToken(t, sessions)

	elsewhere := session.Addresses{Server: "https://elsewhere.example.org", SignInServer: "https://account.example.org"}
	servers.addresses = elsewhere
	access, err := sessions.GetLiveAccess(t.Context())

	if err != nil || access.Token != "" || access.Addresses != elsewhere {
		t.Errorf("token %q for %+v, %v, want none for the addresses the settings hold", access.Token, access.Addresses, err)
	}
}

func TestGetAccessReturnsTheServerAddressesTheSessionWasOpenedFor(t *testing.T) {
	servers := newSettings()
	opened := servers.addresses
	sessions, _, _ := newSignInWithSettings(0, servers)

	access, err := sessions.GetAccess(t.Context())

	if err != nil || access.Token != "session-1" || access.Addresses != opened {
		t.Errorf("token %q for %+v, %v, want session-1 for %+v", access.Token, access.Addresses, err, opened)
	}
}
