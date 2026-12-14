package session

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	domain "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/session/contact"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/session/failure"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/session/signin"
)

// These are the times of the sign-in and of the failures the tests expect.
const (
	challengeLifetime    = 60 * time.Second
	retryWithoutIdentity = 5 * time.Second
	retryAfterFailure    = 30 * time.Second
	longestRetry         = 5 * time.Minute
)

func getFixedNow() time.Time {
	return time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
}

type fakeIdentity struct {
	getFn  func(ctx context.Context) (domain.Identity, error)
	signFn func(ctx context.Context, message []byte) ([]byte, error)

	getCalls     int
	getDeadlines []bool
	signCalls    int
	signMessages [][]byte
	signDeadline []bool
}

func (f *fakeIdentity) GetPublicIdentity(ctx context.Context) (domain.Identity, error) {
	f.getCalls++
	_, hasDeadline := ctx.Deadline()
	f.getDeadlines = append(f.getDeadlines, hasDeadline)
	if f.getFn != nil {
		return f.getFn(ctx)
	}
	return domain.Identity{
		DeviceSignKey: []byte("dev-sign-key"),
		Chain:         []byte("dev-chain"),
	}, nil
}

func (f *fakeIdentity) SignAsDevice(ctx context.Context, message []byte) ([]byte, error) {
	f.signCalls++
	_, hasDeadline := ctx.Deadline()
	f.signDeadline = append(f.signDeadline, hasDeadline)
	f.signMessages = append(f.signMessages, bytes.Clone(message))
	if f.signFn != nil {
		return f.signFn(ctx, message)
	}
	return append([]byte("sig:"), message...), nil
}

type fakeServer struct {
	challengeFn func(ctx context.Context, key []byte) (domain.Challenge, error)
	signInFn    func(ctx context.Context, proof domain.Proof) (domain.Session, error)

	challengeKeys [][]byte
	proofs        []domain.Proof
}

func (f *fakeServer) GetChallenge(ctx context.Context, deviceSignKey []byte) (domain.Challenge, error) {
	f.challengeKeys = append(f.challengeKeys, bytes.Clone(deviceSignKey))
	if f.challengeFn != nil {
		return f.challengeFn(ctx, deviceSignKey)
	}
	return domain.Challenge{
		ID:        []byte("chal-id"),
		Message:   []byte("chal-msg"),
		ExpiresAt: getFixedNow().Add(challengeLifetime),
	}, nil
}

func (f *fakeServer) SignIn(ctx context.Context, proof domain.Proof) (domain.Session, error) {
	f.proofs = append(f.proofs, proof)
	if f.signInFn != nil {
		return f.signInFn(ctx, proof)
	}
	return domain.Session{
		Token:     "tok-1",
		ExpiresAt: getFixedNow().Add(10 * time.Minute),
	}, nil
}

type fakeHealth struct {
	reportFn func(ctx context.Context, item health.Item) error
	clearFn  func(ctx context.Context, key string) error

	reported []health.Item
	cleared  []string
}

func (f *fakeHealth) Report(ctx context.Context, item health.Item) error {
	f.reported = append(f.reported, item)
	if f.reportFn != nil {
		return f.reportFn(ctx, item)
	}
	return nil
}

func (f *fakeHealth) Clear(ctx context.Context, key string) error {
	f.cleared = append(f.cleared, key)
	if f.clearFn != nil {
		return f.clearFn(ctx, key)
	}
	return nil
}

type fakeClock struct {
	now    time.Time
	waits  []time.Duration
	waitFn func(ctx context.Context, d time.Duration) error
}

func (f *fakeClock) Now() time.Time { return f.now }

func (f *fakeClock) Wait(ctx context.Context, d time.Duration) error {
	f.waits = append(f.waits, d)
	if f.waitFn != nil {
		return f.waitFn(ctx, d)
	}
	return ctx.Err()
}

type fakeChains struct {
	adopted [][]byte
	adoptFn func(ctx context.Context, chain []byte) error
}

func (f *fakeChains) AdoptChain(ctx context.Context, chain []byte) error {
	f.adopted = append(f.adopted, bytes.Clone(chain))
	if f.adoptFn != nil {
		return f.adoptFn(ctx, chain)
	}
	return nil
}

type fakeJitter struct {
	pick func(limit time.Duration) time.Duration
}

func (f *fakeJitter) Pick(limit time.Duration) time.Duration {
	if f.pick != nil {
		return f.pick(limit)
	}
	return limit
}

type keepHarness struct {
	identity *fakeIdentity
	server   *fakeServer
	health   *fakeHealth
	clock    *fakeClock
	chains   *fakeChains
	jitter   *fakeJitter
	reported []error
	signIn   *signin.SignIn
	keep     *Keep
	contact  *contact.Contact
}

func newKeepHarness() *keepHarness {
	id := &fakeIdentity{}
	srv := &fakeServer{}
	hlth := &fakeHealth{}
	clk := &fakeClock{now: getFixedNow()}
	ch := &fakeChains{}
	h := &keepHarness{identity: id, server: srv, health: hlth, clock: clk, chains: ch, jitter: &fakeJitter{}}
	h.signIn = signin.NewSignIn(signin.Deps{Identity: id, Server: srv, Clock: clk, Chains: ch})
	failures := failure.NewFailures(failure.Deps{
		Health: hlth, Jitter: h.jitter, Report: func(_ context.Context, err error) { h.reported = append(h.reported, err) },
	})
	h.contact = contact.New()
	h.keep = NewKeep(Deps{SignIn: h.signIn, Failures: failures, Clock: clk, Chains: ch, Contact: h.contact})
	return h
}

func TestKeepRefreshSignInFlowAndTokenState(t *testing.T) {
	h := newKeepHarness()
	if h.signIn.GetToken() != "" {
		t.Fatalf("initial token = %q, want empty", h.signIn.GetToken())
	}
	if h.signIn.IsDeleted() {
		t.Fatalf("initial IsDeleted = true, want false")
	}

	if err := h.keep.Refresh(t.Context(), h.signIn.GetToken()); err != nil {
		t.Fatalf("Refresh returned error: %v", err)
	}
	if h.signIn.GetToken() != "tok-1" {
		t.Errorf("token = %q, want tok-1", h.signIn.GetToken())
	}
	if len(h.identity.getDeadlines) != 1 || !h.identity.getDeadlines[0] {
		t.Errorf("GetPublicIdentity context lacked deadline")
	}
	if len(h.identity.signDeadline) != 1 || !h.identity.signDeadline[0] {
		t.Errorf("SignAsDevice context lacked deadline")
	}
	if len(h.server.challengeKeys) != 1 || !bytes.Equal(h.server.challengeKeys[0], []byte("dev-sign-key")) {
		t.Errorf("GetChallenge received wrong device key")
	}
	if len(h.server.proofs) != 1 {
		t.Fatalf("SignIn calls = %d, want 1", len(h.server.proofs))
	}
	proof := h.server.proofs[0]
	if !bytes.Equal(proof.ChallengeID, []byte("chal-id")) ||
		!bytes.Equal(proof.DeviceSignKey, []byte("dev-sign-key")) ||
		!bytes.Equal(proof.Signature, []byte("sig:chal-msg")) ||
		!bytes.Equal(proof.Chain, []byte("dev-chain")) {
		t.Errorf("unexpected proof: %+v", proof)
	}

	h.signIn.SetDeleted()
	if !h.signIn.IsDeleted() {
		t.Errorf("IsDeleted = false after SetDeleted")
	}
	if h.signIn.GetToken() != "" {
		t.Errorf("token = %q after SetDeleted, want empty", h.signIn.GetToken())
	}

	h.server.signInFn = func(context.Context, domain.Proof) (domain.Session, error) {
		return domain.Session{Token: "tok-2", ExpiresAt: getFixedNow().Add(5 * time.Minute)}, nil
	}
	if err := h.keep.Refresh(t.Context(), h.signIn.GetToken()); err != nil {
		t.Fatalf("second Refresh returned error: %v", err)
	}
	if h.signIn.IsDeleted() {
		t.Errorf("IsDeleted = true after successful Refresh")
	}
	if h.signIn.GetToken() != "tok-2" {
		t.Errorf("token = %q, want tok-2", h.signIn.GetToken())
	}
}

func TestKeepReportsAFailedSignInOnceForEachNewConcern(t *testing.T) {
	h := newKeepHarness()
	refusal := fmt.Errorf("sign in: %w", domain.ErrUnauthenticated)
	h.server.signInFn = func(context.Context, domain.Proof) (domain.Session, error) { return domain.Session{}, refusal }

	h.keep.signIn(t.Context())
	h.keep.signIn(t.Context())
	h.server.signInFn = func(context.Context, domain.Proof) (domain.Session, error) {
		return domain.Session{}, domain.ErrUnreachable
	}
	h.keep.signIn(t.Context())

	if len(h.reported) != 2 || !errors.Is(h.reported[0], refusal) || !errors.Is(h.reported[1], domain.ErrUnreachable) {
		t.Errorf("reported = %v, want the refusal once, then the unreachable server", h.reported)
	}
}

func TestKeepClosesTheSignInChannelAtASignInThatSucceedsOnly(t *testing.T) {
	h := newKeepHarness()
	refused := h.signIn.GetSignIns().WatchSignIn(h.signIn.GetSignIns().CountSignIns())
	h.server.signInFn = func(context.Context, domain.Proof) (domain.Session, error) {
		return domain.Session{}, domain.ErrUnauthenticated
	}
	if err := h.keep.Refresh(t.Context(), h.signIn.GetToken()); !errors.Is(err, domain.ErrUnauthenticated) {
		t.Fatalf("Refresh = %v, want the refusal", err)
	}
	select {
	case <-refused:
		t.Fatal("the channel closed at a refused sign-in")
	default:
	}

	h.server.signInFn = nil
	if err := h.keep.Refresh(t.Context(), h.signIn.GetToken()); err != nil {
		t.Fatal(err)
	}

	select {
	case <-refused:
	default:
		t.Fatal("the channel stayed open after a sign-in that succeeded")
	}
	select {
	case <-h.signIn.GetSignIns().WatchSignIn(h.signIn.GetSignIns().CountSignIns()):
		t.Fatal("the channel of the next sign-in is closed already")
	default:
	}
}

func TestKeepOpenErrorPathsPreserveState(t *testing.T) {
	t.Run("GetPublicIdentity error stops early", func(t *testing.T) {
		h := newKeepHarness()
		boom := errors.New("id error")
		h.identity.getFn = func(context.Context) (domain.Identity, error) { return domain.Identity{}, boom }
		if err := h.keep.Refresh(t.Context(), h.signIn.GetToken()); !errors.Is(err, boom) {
			t.Fatalf("err = %v, want %v", err, boom)
		}
		if len(h.server.challengeKeys) != 0 {
			t.Errorf("expected no GetChallenge calls")
		}
	})

	t.Run("GetChallenge error stops early", func(t *testing.T) {
		h := newKeepHarness()
		boom := errors.New("challenge error")
		h.server.challengeFn = func(context.Context, []byte) (domain.Challenge, error) { return domain.Challenge{}, boom }
		if err := h.keep.Refresh(t.Context(), h.signIn.GetToken()); !errors.Is(err, boom) {
			t.Fatalf("err = %v, want %v", err, boom)
		}
		if h.identity.signCalls != 0 {
			t.Errorf("expected no SignAsDevice calls")
		}
	})

	t.Run("SignAsDevice error stops early", func(t *testing.T) {
		h := newKeepHarness()
		boom := errors.New("sign error")
		h.identity.signFn = func(context.Context, []byte) ([]byte, error) { return nil, boom }
		if err := h.keep.Refresh(t.Context(), h.signIn.GetToken()); !errors.Is(err, boom) {
			t.Fatalf("err = %v, want %v", err, boom)
		}
		if len(h.server.proofs) != 0 {
			t.Errorf("expected no SignIn calls")
		}
	})

	t.Run("SignIn error preserves previous token", func(t *testing.T) {
		h := newKeepHarness()
		if err := h.keep.Refresh(t.Context(), h.signIn.GetToken()); err != nil {
			t.Fatalf("initial Refresh: %v", err)
		}
		boom := errors.New("signin error")
		h.server.signInFn = func(context.Context, domain.Proof) (domain.Session, error) { return domain.Session{}, boom }
		if err := h.keep.Refresh(t.Context(), h.signIn.GetToken()); !errors.Is(err, boom) {
			t.Fatalf("err = %v, want %v", err, boom)
		}
		if h.signIn.GetToken() != "tok-1" {
			t.Errorf("token = %q, want tok-1 preserved", h.signIn.GetToken())
		}
	})
}

func TestKeepSignInRenewalDurationBounds(t *testing.T) {
	cases := []struct {
		name      string
		expiresIn time.Duration
		wantWait  time.Duration
	}{
		{name: "normal expiry subtracts renewBeforeExpiry and the second the server rounds away", expiresIn: 10 * time.Minute, wantWait: 9*time.Minute - time.Second},
		{name: "boundary expiry equals shortestRenewal", expiresIn: 65 * time.Second, wantWait: shortestRenewal},
		{name: "short expiry clamps to shortestRenewal", expiresIn: 30 * time.Second, wantWait: shortestRenewal},
		{name: "expired session clamps to shortestRenewal", expiresIn: -10 * time.Second, wantWait: shortestRenewal},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newKeepHarness()
			h.server.signInFn = func(context.Context, domain.Proof) (domain.Session, error) {
				return domain.Session{Token: "tok", ExpiresAt: getFixedNow().Add(tc.expiresIn)}, nil
			}
			if wait := h.keep.signIn(t.Context()); wait != tc.wantWait {
				t.Errorf("wait = %v, want %v", wait, tc.wantWait)
			}
		})
	}
}

func TestKeepBackOffExponentialCapAndReset(t *testing.T) {
	t.Run("doubles up to longestRetry and resets on success", func(t *testing.T) {
		h := newKeepHarness()
		h.server.signInFn = func(context.Context, domain.Proof) (domain.Session, error) {
			return domain.Session{}, domain.ErrUnreachable
		}
		want := []time.Duration{
			30 * time.Second,
			1 * time.Minute,
			2 * time.Minute,
			4 * time.Minute,
			5 * time.Minute,
			5 * time.Minute,
		}
		for i, w := range want {
			if got := h.keep.signIn(t.Context()); got != w {
				t.Errorf("failure %d: wait = %v, want %v", i, got, w)
			}
		}
		h.server.signInFn = nil
		if got := h.keep.signIn(t.Context()); got != 9*time.Minute-time.Second {
			t.Errorf("success wait = %v, want 8m59s", got)
		}
		h.server.signInFn = func(context.Context, domain.Proof) (domain.Session, error) {
			return domain.Session{}, domain.ErrUnreachable
		}
		if got := h.keep.signIn(t.Context()); got != 30*time.Second {
			t.Errorf("after reset wait = %v, want 30s", got)
		}
	})
}

func TestKeepWaitsAtLeastTheRetryAfterOfARateLimitedSignIn(t *testing.T) {
	for _, tc := range []struct {
		name       string
		retryAfter time.Duration
		wantWait   time.Duration
		wantText   string
	}{
		{"longer than the backoff", 3 * time.Minute, 3 * time.Minute, "The sync server is busy. Numen tries again in 3 minutes."},
		{"shorter than the backoff", 10 * time.Second, retryAfterFailure, "The sync server is busy. Numen tries again in 1 minute."},
		{"longer than the longest retry", time.Hour, longestRetry, "The sync server is busy. Numen tries again in 5 minutes."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newKeepHarness()
			h.server.challengeFn = func(context.Context, []byte) (domain.Challenge, error) {
				return domain.Challenge{}, domain.RateLimitedError{RetryAfter: tc.retryAfter, Cause: errors.New("too many requests")}
			}

			wait := h.keep.signIn(t.Context())

			if wait != tc.wantWait {
				t.Errorf("wait = %v, want %v", wait, tc.wantWait)
			}
			if len(h.health.reported) != 1 || h.health.reported[0].Key != "rate-limited" || h.health.reported[0].Text != tc.wantText {
				t.Errorf("reported = %+v, want the rate-limited item %q", h.health.reported, tc.wantText)
			}
		})
	}
}

func TestKeepRaiseMapsConcernsAndHandlesHealth(t *testing.T) {
	t.Run("canceled context returns zero without reporting", func(t *testing.T) {
		h := newKeepHarness()
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		wait := h.keep.raise(ctx, domain.ErrUnreachable)
		if wait != 0 {
			t.Errorf("wait = %v, want 0", wait)
		}
		if len(h.health.reported) != 0 || len(h.health.cleared) != 0 {
			t.Errorf("expected no health calls on canceled ctx")
		}
	})

	cases := []struct {
		name      string
		isDeleted bool
		err       error
		wantKey   string
		wantText  string
		wantRetry time.Duration
		isError   bool
	}{
		{
			name:      "update required",
			err:       fmt.Errorf("wrap: %w", domain.ErrUpdateRequired),
			wantKey:   "update-required",
			wantText:  "Update Numen",
			wantRetry: retryAfterFailure,
			isError:   true,
		},
		{
			name:      "server unreachable",
			err:       fmt.Errorf("wrap: %w", domain.ErrUnreachable),
			wantKey:   "server-unreachable",
			wantText:  "Could not reach the sync server",
			wantRetry: retryAfterFailure,
		},
		{
			name:      "account deleted when deleted and unauthenticated",
			isDeleted: true,
			err:       fmt.Errorf("wrap: %w", domain.ErrUnauthenticated),
			wantKey:   "account-deleted",
			wantText:  "Your cloud data was deleted",
			wantRetry: retryAfterFailure,
			isError:   true,
		},
		{
			name:      "unauthenticated without deletion is sign-in-failed",
			isDeleted: false,
			err:       domain.ErrUnauthenticated,
			wantKey:   "sign-in-failed",
			wantText:  "Could not sign in",
			wantRetry: retryAfterFailure,
			isError:   true,
		},
		{
			name:      "unreachable when deleted stays server-unreachable",
			isDeleted: true,
			err:       domain.ErrUnreachable,
			wantKey:   "server-unreachable",
			wantText:  "Could not reach the sync server",
			wantRetry: retryAfterFailure,
		},
		{
			name:      "key store failure",
			err:       fmt.Errorf("wrap: %w", domain.ErrKeyStore),
			wantKey:   "key-store-failed",
			wantText:  "Could not read this device's identity. Check the system keychain.",
			wantRetry: retryAfterFailure,
			isError:   true,
		},
		{
			name:      "generic error is sign-in-failed",
			err:       errors.New("unexpected"),
			wantKey:   "sign-in-failed",
			wantText:  "Could not sign in",
			wantRetry: retryAfterFailure,
			isError:   true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newKeepHarness()
			if tc.isDeleted {
				h.signIn.SetDeleted()
			}
			gotRetry := h.keep.raise(t.Context(), tc.err)
			if gotRetry != tc.wantRetry {
				t.Errorf("retry = %v, want %v", gotRetry, tc.wantRetry)
			}
			if len(h.health.reported) != 1 {
				t.Fatalf("reported len = %d, want 1", len(h.health.reported))
			}
			item := h.health.reported[0]
			wantSeverity := health.Warning
			if tc.isError {
				wantSeverity = health.Error
			}
			if item.Key != tc.wantKey || item.Text != tc.wantText || item.Severity != wantSeverity {
				t.Errorf("item = %+v, want key=%q text=%q severity=%v", item, tc.wantKey, tc.wantText, wantSeverity)
			}
		})
	}
}

func TestKeepRaiseReportsNothingWithoutAnIdentity(t *testing.T) {
	t.Run("asks again after five seconds and raises no item", func(t *testing.T) {
		h := newKeepHarness()
		wait := h.keep.raise(t.Context(), fmt.Errorf("wrap: %w", domain.ErrNoIdentity))
		if wait != retryWithoutIdentity {
			t.Errorf("wait = %v, want %v", wait, retryWithoutIdentity)
		}
		if len(h.health.reported) != 0 {
			t.Errorf("reported = %+v, want none", h.health.reported)
		}
	})

	t.Run("clears the item of an earlier failure", func(t *testing.T) {
		h := newKeepHarness()
		h.keep.raise(t.Context(), domain.ErrUnreachable)
		clearedBefore := len(h.health.cleared)
		h.keep.raise(t.Context(), domain.ErrNoIdentity)
		if len(h.health.reported) != 1 || !slices.Equal(h.health.cleared[clearedBefore:], []string{"server-unreachable"}) {
			t.Errorf("reported = %+v, cleared = %v, want server-unreachable cleared and nothing else reported",
				h.health.reported, h.health.cleared)
		}
	})
}

func TestKeepRaiseRevokedAndChainAdoption(t *testing.T) {
	t.Run("adopts chain and reports device-revoked", func(t *testing.T) {
		h := newKeepHarness()
		wait := h.keep.raise(t.Context(), domain.DeviceRevokedError{Chain: []byte("new-chain")})
		if wait != retryAfterFailure {
			t.Errorf("wait = %v, want %v", wait, retryAfterFailure)
		}
		if len(h.chains.adopted) != 1 || !bytes.Equal(h.chains.adopted[0], []byte("new-chain")) {
			t.Errorf("adopted = %v, want [new-chain]", h.chains.adopted)
		}
		if len(h.health.reported) != 1 || h.health.reported[0].Key != "device-revoked" {
			t.Errorf("reported = %+v, want device-revoked", h.health.reported)
		}
	})

	t.Run("nil Chains still reports device-revoked", func(t *testing.T) {
		h := newKeepHarness()
		h.keep.deps.Chains = nil
		h.keep.raise(t.Context(), domain.DeviceRevokedError{Chain: []byte("chain")})
		if len(h.health.reported) != 1 || h.health.reported[0].Key != "device-revoked" {
			t.Errorf("reported = %+v, want device-revoked", h.health.reported)
		}
	})

	t.Run("AdoptChain failure falls back to sign-in-failed", func(t *testing.T) {
		h := newKeepHarness()
		h.chains.adoptFn = func(context.Context, []byte) error { return errors.New("adopt failed") }
		h.keep.raise(t.Context(), domain.DeviceRevokedError{Chain: []byte("chain")})
		if len(h.health.reported) != 1 || h.health.reported[0].Key != "sign-in-failed" {
			t.Errorf("reported = %+v, want sign-in-failed", h.health.reported)
		}
	})
}

func TestKeepHealthDeduplicationSwitchingAndClearLeft(t *testing.T) {
	t.Run("same concern does not re-report; switching clears old key first", func(t *testing.T) {
		h := newKeepHarness()
		h.keep.raise(t.Context(), domain.ErrUnreachable)
		h.keep.raise(t.Context(), domain.ErrUnreachable)
		if len(h.health.reported) != 1 {
			t.Fatalf("reported len = %d, want 1", len(h.health.reported))
		}

		clearedBefore := len(h.health.cleared)
		h.keep.raise(t.Context(), domain.ErrUpdateRequired)
		if len(h.health.cleared) != clearedBefore+1 || h.health.cleared[clearedBefore] != "server-unreachable" {
			t.Errorf("expected server-unreachable to be cleared before reporting update-required; cleared = %v", h.health.cleared)
		}
		if len(h.health.reported) != 2 || h.health.reported[1].Key != "update-required" {
			t.Errorf("reported = %+v", h.health.reported)
		}
	})

	t.Run("failed Clear prevents reporting new concern", func(t *testing.T) {
		h := newKeepHarness()
		h.keep.raise(t.Context(), domain.ErrUnreachable)
		h.health.clearFn = func(context.Context, string) error { return errors.New("clear failed") }
		h.keep.raise(t.Context(), domain.ErrUpdateRequired)
		if len(h.health.reported) != 1 {
			t.Errorf("reported len = %d, want 1 when clear fails", len(h.health.reported))
		}
	})

	t.Run("failed Report retries on next raise", func(t *testing.T) {
		h := newKeepHarness()
		failReport := true
		h.health.reportFn = func(context.Context, health.Item) error {
			if failReport {
				return errors.New("report failed")
			}
			return nil
		}
		h.keep.raise(t.Context(), domain.ErrUnreachable)
		failReport = false
		h.keep.raise(t.Context(), domain.ErrUnreachable)
		if len(h.health.reported) != 2 {
			t.Errorf("reported len = %d, want 2", len(h.health.reported))
		}
	})

	t.Run("clearLeft clears all seven keys once and retries after partial failure", func(t *testing.T) {
		h := newKeepHarness()
		failOn := "update-required"
		h.health.clearFn = func(_ context.Context, key string) error {
			if key == failOn {
				return errors.New("host busy")
			}
			return nil
		}
		h.keep.deps.Failures.Clear(t.Context())

		failOn = ""
		h.health.cleared = nil
		h.keep.deps.Failures.Clear(t.Context())
		wantKeys := []string{
			"server-unreachable",
			"update-required",
			"device-revoked",
			"account-deleted",
			"sign-in-failed",
			"rate-limited",
			"key-store-failed",
		}
		if !slices.Equal(h.health.cleared, wantKeys) {
			t.Errorf("cleared = %v, want %v", h.health.cleared, wantKeys)
		}

		h.health.cleared = nil
		h.keep.deps.Failures.Clear(t.Context())
		if len(h.health.cleared) != 0 {
			t.Errorf("second Clear cleared %v, want none", h.health.cleared)
		}
	})
}

func TestKeepExecuteLoopAndCancellation(t *testing.T) {
	t.Run("backs off on failures then clears on success and stops on Wait error", func(t *testing.T) {
		h := newKeepHarness()
		attempt := 0
		h.server.challengeFn = func(context.Context, []byte) (domain.Challenge, error) {
			attempt++
			if attempt <= 2 {
				return domain.Challenge{}, domain.ErrUnreachable
			}
			return domain.Challenge{ID: []byte("c1"), Message: []byte("m1"), ExpiresAt: getFixedNow().Add(challengeLifetime)}, nil
		}

		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		h.clock.waitFn = func(ctx context.Context, _ time.Duration) error {
			if len(h.clock.waits) == 3 {
				cancel()
				return ctx.Err()
			}
			return nil
		}

		err := h.keep.Execute(ctx)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Execute err = %v, want context.Canceled", err)
		}
		wantWaits := []time.Duration{30 * time.Second, 1 * time.Minute, 9*time.Minute - time.Second}
		if !slices.Equal(h.clock.waits, wantWaits) {
			t.Errorf("waits = %v, want %v", h.clock.waits, wantWaits)
		}
		if h.signIn.GetToken() != "tok-1" {
			t.Errorf("token = %q, want tok-1", h.signIn.GetToken())
		}
	})

	t.Run("stops before Wait when context canceled during signIn", func(t *testing.T) {
		h := newKeepHarness()
		ctx, cancel := context.WithCancel(t.Context())
		h.server.challengeFn = func(context.Context, []byte) (domain.Challenge, error) {
			cancel()
			return domain.Challenge{}, context.Canceled
		}
		err := h.keep.Execute(ctx)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Execute err = %v, want context.Canceled", err)
		}
		if len(h.clock.waits) != 0 {
			t.Errorf("expected no Wait calls after ctx cancel, got %v", h.clock.waits)
		}
	})
}

func TestKeepRefreshAdoptsTheChainOfAServerThatRefusedTheFirstSignInAndSignsInAgain(t *testing.T) {
	h := newKeepHarness()
	h.server.signInFn = func(_ context.Context, proof domain.Proof) (domain.Session, error) {
		if bytes.Equal(proof.Chain, []byte("dev-chain")) {
			return domain.Session{}, domain.ChainStaleError{Head: []byte("winner-chain")}
		}
		return domain.Session{Token: "tok-2", ExpiresAt: getFixedNow().Add(10 * time.Minute)}, nil
	}
	h.chains.adoptFn = func(context.Context, []byte) error {
		h.identity.getFn = func(context.Context) (domain.Identity, error) {
			return domain.Identity{DeviceSignKey: []byte("dev-sign-key"), Chain: []byte("winner-chain")}, nil
		}
		return nil
	}

	if err := h.keep.Refresh(t.Context(), h.signIn.GetToken()); err != nil {
		t.Fatalf("Refresh = %v, want a sign-in with the adopted chain", err)
	}

	if len(h.chains.adopted) != 1 || !bytes.Equal(h.chains.adopted[0], []byte("winner-chain")) {
		t.Errorf("adopted = %q, want the chain of the server", h.chains.adopted)
	}
	if len(h.server.proofs) != 2 || !bytes.Equal(h.server.proofs[1].Chain, []byte("winner-chain")) {
		t.Errorf("proofs = %+v, want a second sign-in with the adopted chain", h.server.proofs)
	}
	if h.signIn.GetToken() != "tok-2" {
		t.Errorf("token = %q, want tok-2", h.signIn.GetToken())
	}
}

func TestKeepRefreshReturnsTheAdoptionErrorAndSignsInOnce(t *testing.T) {
	h := newKeepHarness()
	h.server.signInFn = func(context.Context, domain.Proof) (domain.Session, error) {
		return domain.Session{}, domain.ChainStaleError{Head: []byte("winner-chain")}
	}
	refused := errors.New("the chain voids this device")
	h.chains.adoptFn = func(context.Context, []byte) error { return refused }

	err := h.keep.Refresh(t.Context(), h.signIn.GetToken())

	if !errors.Is(err, refused) || len(h.server.proofs) != 1 {
		t.Errorf("Refresh = %v after %d sign-ins, want the refusal after one", err, len(h.server.proofs))
	}
}

func TestKeepRefreshSignsInAgainOnceWhenTheServerStaysStale(t *testing.T) {
	h := newKeepHarness()
	h.server.signInFn = func(context.Context, domain.Proof) (domain.Session, error) {
		return domain.Session{}, domain.ChainStaleError{Head: []byte("winner-chain")}
	}

	err := h.keep.Refresh(t.Context(), h.signIn.GetToken())

	if stale, isStale := errors.AsType[domain.ChainStaleError](err); !isStale || string(stale.Head) != "winner-chain" || len(h.server.proofs) != 2 {
		t.Errorf("Refresh = %v after %d sign-ins, want the stale refusal after two", err, len(h.server.proofs))
	}
}

func TestKeepRefreshSignsInOnceForCallsAtTheSameTimeWithTheSameEndedSession(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newKeepHarness()
		if err := h.keep.Refresh(t.Context(), ""); err != nil {
			t.Fatal(err)
		}
		ended := h.signIn.GetToken()
		release := make(chan struct{})
		h.server.signInFn = func(context.Context, domain.Proof) (domain.Session, error) {
			<-release
			return domain.Session{Token: "tok-2", ExpiresAt: getFixedNow().Add(time.Hour)}, nil
		}

		var callers sync.WaitGroup
		failures := make(chan error, 20)
		for range 20 {
			callers.Go(func() { failures <- h.keep.Refresh(t.Context(), ended) })
		}
		synctest.Wait()
		close(release)
		callers.Wait()
		close(failures)

		for err := range failures {
			if err != nil {
				t.Errorf("Refresh = %v, want the shared sign-in", err)
			}
		}
		if len(h.server.challengeKeys) != 2 || len(h.server.proofs) != 2 || h.signIn.GetToken() != "tok-2" {
			t.Errorf("challenges = %d, sign-ins = %d, token = %q, want one more of each and the new session", len(h.server.challengeKeys), len(h.server.proofs), h.signIn.GetToken())
		}
	})
}

func TestKeepRefreshSignsInNotAgainWhenTheSessionChangedSinceTheCallFailed(t *testing.T) {
	h := newKeepHarness()
	if err := h.keep.Refresh(t.Context(), ""); err != nil {
		t.Fatal(err)
	}

	if err := h.keep.Refresh(t.Context(), "an older session"); err != nil {
		t.Fatal(err)
	}

	if len(h.server.proofs) != 1 {
		t.Errorf("sign-ins = %d, want only the first", len(h.server.proofs))
	}
}

func TestKeepRefreshEndsTheSharedSignInNotWithTheCallerThatStartedIt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newKeepHarness()
		entered, release := make(chan struct{}), make(chan struct{})
		var enter sync.Once
		h.server.signInFn = func(ctx context.Context, _ domain.Proof) (domain.Session, error) {
			enter.Do(func() { close(entered) })
			<-release
			if err := ctx.Err(); err != nil {
				return domain.Session{}, err
			}
			return domain.Session{Token: "tok-1", ExpiresAt: getFixedNow().Add(time.Hour)}, nil
		}
		first, cancel := context.WithCancel(t.Context())
		started := make(chan error, 1)
		go func() { started <- h.keep.Refresh(first, "") }()
		<-entered
		joined := make(chan error, 1)
		go func() { joined <- h.keep.Refresh(t.Context(), "") }()
		synctest.Wait()

		cancel()
		if err := <-started; !errors.Is(err, context.Canceled) {
			t.Errorf("Refresh of the canceled caller = %v, want context.Canceled", err)
		}
		close(release)

		if err := <-joined; err != nil || h.signIn.GetToken() != "tok-1" {
			t.Errorf("Refresh of the other caller = %v with token %q, want the session", err, h.signIn.GetToken())
		}
	})
}

func TestKeepKeepsTheDeletionThatCameDuringASignIn(t *testing.T) {
	h := newKeepHarness()
	entered, release := make(chan struct{}), make(chan struct{})
	h.server.signInFn = func(context.Context, domain.Proof) (domain.Session, error) {
		close(entered)
		<-release
		return domain.Session{Token: "tok-1", ExpiresAt: getFixedNow().Add(time.Hour)}, nil
	}
	done := make(chan error, 1)
	go func() { done <- h.keep.Refresh(t.Context(), "") }()
	<-entered

	h.signIn.SetDeleted()
	close(release)
	err := <-done

	if !h.signIn.IsDeleted() || h.signIn.GetToken() != "" {
		t.Errorf("deleted = %v, token = %q, want the deletion kept and no session", h.signIn.IsDeleted(), h.signIn.GetToken())
	}
	if !errors.Is(err, domain.ErrUnauthenticated) {
		t.Errorf("Refresh = %v, want a refused session", err)
	}
}

func TestKeepPicksTheWaitAfterAFailureFromTheUpperHalfOfTheBackoff(t *testing.T) {
	h := newKeepHarness()
	var limits []time.Duration
	h.jitter.pick = func(limit time.Duration) time.Duration {
		limits = append(limits, limit)
		return 0
	}
	h.server.signInFn = func(context.Context, domain.Proof) (domain.Session, error) {
		return domain.Session{}, domain.ErrUnreachable
	}

	first, second := h.keep.signIn(t.Context()), h.keep.signIn(t.Context())

	if first != retryAfterFailure/2 || second != retryAfterFailure || !slices.Equal(limits, []time.Duration{retryAfterFailure / 2, retryAfterFailure}) {
		t.Errorf("waits = %v, %v with jitter limits %v, want half of 30s and of 1m", first, second, limits)
	}
}

func TestKeepRecordsHowTheLastSignInEnded(t *testing.T) {
	h := newKeepHarness()
	h.server.signInFn = func(context.Context, domain.Proof) (domain.Session, error) {
		return domain.Session{}, domain.ErrUnreachable
	}

	h.keep.signIn(t.Context())
	if err := h.contact.GetFailure(); !errors.Is(err, domain.ErrUnreachable) {
		t.Errorf("contact after a sign-in the server did not answer = %v, want %v", err, domain.ErrUnreachable)
	}

	h.server.signInFn = nil
	h.keep.signIn(t.Context())
	if err := h.contact.GetFailure(); err != nil {
		t.Errorf("contact after a sign-in that succeeded = %v, want nil", err)
	}

	h.server.signInFn = func(context.Context, domain.Proof) (domain.Session, error) {
		return domain.Session{}, domain.ErrUnreachable
	}
	if err := h.keep.Refresh(t.Context(), h.signIn.GetToken()); !errors.Is(err, domain.ErrUnreachable) {
		t.Errorf("Refresh while the server is away = %v, want %v", err, domain.ErrUnreachable)
	}
	if err := h.contact.GetFailure(); !errors.Is(err, domain.ErrUnreachable) {
		t.Errorf("contact after a refresh the server did not answer = %v, want %v", err, domain.ErrUnreachable)
	}
}

func TestKeepRefreshSignsInToNothingWhileTheSignInsFail(t *testing.T) {
	h := newKeepHarness()
	h.server.signInFn = func(context.Context, domain.Proof) (domain.Session, error) {
		return domain.Session{}, domain.ErrUnreachable
	}
	h.keep.signIn(t.Context())
	before := len(h.server.proofs)

	for range 5 {
		if err := h.keep.Refresh(t.Context(), h.signIn.GetToken()); !errors.Is(err, domain.ErrUnreachable) {
			t.Fatalf("Refresh during the backoff = %v, want %v", err, domain.ErrUnreachable)
		}
	}

	if sent := len(h.server.proofs) - before; sent != 0 {
		t.Errorf("Refresh during the backoff signed in %d times, want none", sent)
	}
}

func TestKeepRefreshSignsInAgainOnceTheLoopSignedIn(t *testing.T) {
	h := newKeepHarness()
	h.server.signInFn = func(context.Context, domain.Proof) (domain.Session, error) {
		return domain.Session{}, domain.ErrUnreachable
	}
	h.keep.signIn(t.Context())
	h.server.signInFn = nil
	h.keep.signIn(t.Context())
	before := len(h.server.proofs)

	if err := h.keep.Refresh(t.Context(), h.signIn.GetToken()); err != nil {
		t.Fatalf("Refresh after the loop signed in = %v, want nil", err)
	}

	if sent := len(h.server.proofs) - before; sent != 1 {
		t.Errorf("Refresh after the loop signed in signed in %d times, want 1", sent)
	}
}

func TestKeepSignsInWhenWokenWhileItWaitsForAnIdentity(t *testing.T) {
	h := newKeepHarness()
	hasIdentity := false
	h.identity.getFn = func(context.Context) (domain.Identity, error) {
		if !hasIdentity {
			return domain.Identity{}, domain.ErrNoIdentity
		}
		return domain.Identity{DeviceSignKey: []byte("dev-sign-key"), Chain: []byte("dev-chain")}, nil
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	h.clock.waitFn = func(waitCtx context.Context, _ time.Duration) error {
		if len(h.clock.waits) == 1 {
			hasIdentity = true
			h.keep.Wake()
			<-waitCtx.Done()
			return waitCtx.Err()
		}
		cancel()
		return ctx.Err()
	}

	err := h.keep.Execute(ctx)

	if !errors.Is(err, context.Canceled) {
		t.Errorf("Execute = %v, want it stopped in the wait for the renewal", err)
	}
	if h.signIn.GetToken() != "tok-1" {
		t.Errorf("token after the identity was made and the sign-in woken = %q, want tok-1", h.signIn.GetToken())
	}
}

func TestKeepRefreshKeepsTheHeldSessionWhileTheSignInsFail(t *testing.T) {
	h := newKeepHarness()
	h.keep.signIn(t.Context())
	h.server.signInFn = func(context.Context, domain.Proof) (domain.Session, error) {
		return domain.Session{}, domain.ErrUnreachable
	}
	h.keep.signIn(t.Context())
	before := len(h.server.proofs)

	if err := h.keep.Refresh(t.Context(), "an older session"); err != nil {
		t.Errorf("Refresh of a call refused with an older session while tok-1 is held = %v, want nil", err)
	}
	if err := h.keep.Refresh(t.Context(), h.signIn.GetToken()); !errors.Is(err, domain.ErrUnreachable) {
		t.Errorf("Refresh of a call refused with the held session = %v, want %v", err, domain.ErrUnreachable)
	}

	if sent := len(h.server.proofs) - before; sent != 0 {
		t.Errorf("Refresh during the backoff signed in %d times, want none", sent)
	}
	if h.signIn.GetToken() != "tok-1" {
		t.Errorf("token during the backoff = %q, want tok-1", h.signIn.GetToken())
	}
}
