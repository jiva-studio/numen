package accountcheck_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/cloud"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/session/accountcheck"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/session/signin"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/watchchanges"
)

const waitLimit = 5 * time.Second

// hostIdentity is the identity the host keeps; the person deletes it or makes another one.
type hostIdentity struct {
	mu      sync.Mutex
	account string
}

func (h *hostIdentity) setAccount(account string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.account = account
}

func (h *hostIdentity) hasIdentity() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.account != ""
}

func (h *hostIdentity) GetPublicIdentity(context.Context) (session.Identity, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.account == "" {
		return session.Identity{}, session.ErrNoIdentity
	}
	return session.Identity{AccountFingerprint: h.account, DeviceSignKey: []byte("device-" + h.account), Chain: []byte("chain-" + h.account)}, nil
}

func (h *hostIdentity) SignAsDevice(_ context.Context, message []byte) ([]byte, error) {
	return append([]byte("signature:"), message...), nil
}

// syncServer gives each device key the token of its account.
type syncServer struct{}

func (syncServer) GetChallenge(context.Context, []byte) (session.Challenge, error) {
	return session.Challenge{ID: []byte("challenge"), Message: []byte("sign me"), ExpiresAt: time.Now().Add(time.Minute)}, nil
}

func (syncServer) SignIn(_ context.Context, proof session.Proof) (session.Session, error) {
	return session.Session{Token: "token-for-" + string(proof.DeviceSignKey), ExpiresAt: time.Now().Add(time.Hour)}, nil
}

type realClock struct{}

func (realClock) Now() time.Time { return time.Now() }

func (realClock) Wait(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

type noJitter struct{}

func (noJitter) Pick(time.Duration) time.Duration { return 0 }

// hintStream is the stream of hints of the server: it sends the heads of the account and then stays open.
type hintStream struct {
	closed chan struct{}
}

func (s *hintStream) Watch(context.Context) (ports.Watch, error) { return &openWatch{stream: s, isSent: false}, nil }

type openWatch struct {
	stream *hintStream
	isSent bool
}

func (w *openWatch) GetHeartbeat() time.Duration { return time.Hour }

func (w *openWatch) Receive(ctx context.Context) (ports.HintEvent, error) {
	if !w.isSent {
		w.isSent = true
		return ports.HintEvent{Account: &ports.AccountHint{CatalogVersion: 3, ChainLength: 1}}, nil
	}
	<-ctx.Done()
	return ports.HintEvent{}, ctx.Err()
}

func (w *openWatch) Close() error {
	select {
	case w.stream.closed <- struct{}{}:
	default:
	}
	return nil
}

// wakes tells the test when the stream woke the vaults with the heads of the account.
type wakes struct{ all chan struct{} }

func (w wakes) WakeForSeq(domain.VaultID, uint64) {}

func (w wakes) WakeAll() { w.wake() }

func (w wakes) WakeAllNow() { w.wake() }

func (w wakes) wake() {
	select {
	case w.all <- struct{}{}:
	default:
	}
}

type chainWake struct{}

func (chainWake) WakeChain() {}

type device struct {
	host     *hostIdentity
	signIn   *signin.SignIn
	snapshot *cloud.Snapshot
	stream   *hintStream
	identity *accountcheck.Identity
}

// startDevice signs in with the identity of the account, opens the stream of hints and waits until it sent the heads.
func startDevice(t *testing.T, account string) *device {
	t.Helper()
	host := &hostIdentity{account: account}
	signIn := signin.NewSignIn(signin.Deps{Identity: host, Server: syncServer{}, Clock: realClock{}, Chains: nil, Choice: nil})
	if _, err := signIn.Execute(t.Context()); err != nil {
		t.Fatalf("sign-in = %v, want a session", err)
	}
	snapshot, stream, woken := cloud.NewSnapshot(time.Now), &hintStream{closed: make(chan struct{}, 4)}, wakes{all: make(chan struct{}, 4)}
	push := watchchanges.NewWatchChanges(watchchanges.Deps{Hints: stream, SignIns: signIn.GetSignIns(), Host: nil, Links: nil, Waker: woken,
		Snapshot: snapshot, Chain: chainWake{}, Clock: realClock{}, Jitter: noJitter{}})
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- push.Execute(ctx) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Errorf("the stream of hints ended with %v, want the error of its context", err)
		}
	})
	waitFor(t, woken.all, "the stream to send the heads of the account")
	if !snapshot.IsStreamOpen() {
		t.Fatal("the snapshot counts no open stream after the heads of the account")
	}
	return &device{host: host, signIn: signIn, snapshot: snapshot, stream: stream, identity: accountcheck.NewIdentity(host, signIn, snapshot, push)}
}

func waitFor(t *testing.T, signal <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-signal:
	case <-time.After(waitLimit):
		t.Fatalf("waited %v for %s", waitLimit, what)
	}
}

func (d *device) readIdentity(t *testing.T) {
	t.Helper()
	if _, err := d.identity.GetPublicIdentity(t.Context()); err != nil && d.host.hasIdentity() {
		t.Fatalf("read of the identity = %v", err)
	}
}

func TestIdentity_DropsTheSessionTheStreamAndTheKeptReadsOnceTheIdentityIsDeleted(t *testing.T) {
	t.Parallel()
	device := startDevice(t, "account-1")
	device.readIdentity(t)

	device.host.setAccount("")
	device.readIdentity(t)

	if token := device.signIn.GetToken(); token != "" {
		t.Errorf("token = %q after the identity was deleted, want none", token)
	}
	if device.snapshot.IsStreamOpen() {
		t.Error("the snapshot counts the stream of the deleted identity as open")
	}
	waitFor(t, device.stream.closed, "the stream of the deleted identity to close")
}

func TestIdentity_DropsTheSessionTheStreamAndTheKeptReadsOnceTheIdentityBelongsToAnotherAccount(t *testing.T) {
	t.Parallel()
	device := startDevice(t, "account-1")
	device.readIdentity(t)

	device.host.setAccount("account-2")
	device.readIdentity(t)

	if token := device.signIn.GetToken(); token != "" {
		t.Errorf("token = %q after the identity changed its account, want none", token)
	}
	if device.snapshot.IsStreamOpen() {
		t.Error("the snapshot counts the stream of the old account as open")
	}
	waitFor(t, device.stream.closed, "the stream of the old account to close")
}

func TestIdentity_KeepsTheSessionAndTheStreamWhileTheIdentityStays(t *testing.T) {
	t.Parallel()
	device := startDevice(t, "account-1")

	device.readIdentity(t)
	device.readIdentity(t)

	if token := device.signIn.GetToken(); token != "token-for-device-account-1" {
		t.Errorf("token = %q, want the token of the session of the identity", token)
	}
	if !device.snapshot.IsStreamOpen() {
		t.Error("the snapshot counts no open stream while the identity stays")
	}
}
