package shareinvite

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/relay"
	domainshare "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/syncformat"
)

func TestListRequestsAndInvitations_SortingAndFiltering(t *testing.T) {
	t.Parallel()
	owner := newUnitPerson(t)
	env := newUnitEnv(owner)
	exp1 := env.clock.now.Add(time.Hour)
	exp2 := env.clock.now.Add(2 * time.Hour)

	env.hub.offers["id-c"] = &offer{
		id: []byte{3}, vault: "v1", folder: "C", expiresAt: exp1,
		request: &domainshare.LinkRequest{Name: "Dev C", Fingerprint: "FP-C", Code: "333"},
	}
	env.hub.offers["id-a"] = &offer{
		id: []byte{1}, vault: "v1", folder: "A", expiresAt: exp2,
		request: &domainshare.LinkRequest{Name: "Dev A", Fingerprint: "FP-A", Code: "111"},
	}
	env.hub.offers["id-b"] = &offer{
		id: []byte{2}, vault: "v1", folder: "B", expiresAt: exp1,
		request: nil,
	}
	env.hub.offers["id-done"] = &offer{
		id: []byte{4}, vault: "v1", folder: "D", expiresAt: exp1,
		request: &domainshare.LinkRequest{Name: "Done"}, isDone: true,
	}

	reqs := NewListRequests(env.hub).Execute(t.Context())
	if len(reqs) != 2 || reqs[0].ID != "id-a" || reqs[1].ID != "id-c" {
		t.Fatalf("ListRequests = %+v, want [id-a, id-c]", reqs)
	}

	invs := NewListInvitations(env.hub).Execute(t.Context())
	if len(invs) != 3 {
		t.Fatalf("ListInvitations = %+v, want 3 items", invs)
	}
	if invs[0].ID != "id-a" || invs[0].Folder != "A" || !invs[0].ExpiresAt.Equal(exp2) || !invs[0].IsRequested {
		t.Fatalf("invs[0] = %+v", invs[0])
	}
	if invs[1].ID != "id-b" || invs[1].Folder != "B" || !invs[1].ExpiresAt.Equal(exp1) || invs[1].IsRequested {
		t.Fatalf("invs[1] = %+v", invs[1])
	}
	if invs[2].ID != "id-c" || !invs[2].IsRequested {
		t.Fatalf("invs[2] = %+v", invs[2])
	}
}

func TestApprove_ExecuteClaimValidationAndAddReader(t *testing.T) {
	t.Parallel()
	owner := newUnitPerson(t)
	reader := newUnitPerson(t)
	channelID := [idSize]byte{11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26}
	key := hex.EncodeToString(channelID[:])
	sentinel := errors.New("decide failure")

	t.Run("claim rejects unknown, done, nil request, busy request, and expired offer", func(t *testing.T) {
		t.Parallel()
		env := newUnitEnv(owner)

		if err := NewApprove(env.deps, env.hub).Execute(t.Context(), "missing", "FP"); !errors.Is(err, domainshare.ErrUnknownRequest) {
			t.Fatalf("missing err = %v, want ErrUnknownRequest", err)
		}

		env.hub.offers["done"] = &offer{id: channelID[:], expiresAt: env.clock.now.Add(time.Hour), isDone: true, request: &domainshare.LinkRequest{Fingerprint: "FP"}}
		if err := NewApprove(env.deps, env.hub).Execute(t.Context(), "done", "FP"); !errors.Is(err, domainshare.ErrUnknownRequest) {
			t.Fatalf("done err = %v, want ErrUnknownRequest", err)
		}

		env.hub.offers["no-req"] = &offer{id: channelID[:], expiresAt: env.clock.now.Add(time.Hour)}
		if err := NewApprove(env.deps, env.hub).Execute(t.Context(), "no-req", "FP"); !errors.Is(err, domainshare.ErrUnknownRequest) {
			t.Fatalf("no-req err = %v, want ErrUnknownRequest", err)
		}

		env.hub.offers["busy"] = &offer{id: channelID[:], expiresAt: env.clock.now.Add(time.Hour), request: &domainshare.LinkRequest{Fingerprint: "FP"}, isRequestBusy: true}
		if err := NewApprove(env.deps, env.hub).Execute(t.Context(), "busy", "FP"); !errors.Is(err, domainshare.ErrUnknownRequest) {
			t.Fatalf("busy err = %v, want ErrUnknownRequest", err)
		}

		expiredPending := &domainshare.LinkRequest{Fingerprint: "FP"}
		expired := &offer{id: channelID[:], expiresAt: env.clock.now.Add(-time.Second), request: expiredPending}
		env.hub.offers["expired"] = expired
		if err := NewApprove(env.deps, env.hub).Execute(t.Context(), "expired", "FP"); !errors.Is(err, domainshare.ErrLinkExpired) {
			t.Fatalf("expired err = %v, want ErrLinkExpired", err)
		}
		if expired.isRequestBusy {
			t.Fatal("expired claim must not leave isBusy true")
		}
	})

	t.Run("wrong fingerprint releases busy flag, then normalized fingerprint approves at exact expiry", func(t *testing.T) {
		t.Parallel()
		env := newUnitEnv(owner)
		hs := buildUnitHandshake(t, channelID, env.deps.Server)
		p := &domainshare.LinkRequest{Chain: reader.chain, Name: "Anna Laptop", Fingerprint: reader.fingerprint, Code: "123-456"}
		o := &offer{
			id: channelID[:], vault: "v1", folder: "Docs", name: "My Vault",
			expiresAt: env.clock.now, channel: hs.displayerCh, request: p,
		}
		env.hub.offers[key] = o

		if err := NewApprove(env.deps, env.hub).Execute(t.Context(), key, "WRONG"); !errors.Is(err, domainshare.ErrFingerprintNotConfirmed) {
			t.Fatalf("wrong fp err = %v, want ErrFingerprintNotConfirmed", err)
		}
		if o.isRequestBusy || o.isDone || len(env.sharing.calls) != 0 {
			t.Fatalf("after wrong fp: isBusy=%v isDone=%v shareCalls=%d", o.isRequestBusy, o.isDone, len(env.sharing.calls))
		}

		// Normalized case and extra spaces matches and approves.
		normalized := "  " + strings.ToLower(strings.Join(strings.Fields(reader.fingerprint), "   ")) + "  "
		if err := NewApprove(env.deps, env.hub).Execute(t.Context(), key, normalized); err != nil {
			t.Fatalf("Execute approve = %v, want nil", err)
		}
		if !o.isDone {
			t.Fatal("offer must be marked done after approve")
		}
		if len(env.health.cleared) != 1 || env.health.cleared[0] != HealthKey {
			t.Fatalf("health cleared = %v, want [%s]", env.health.cleared, HealthKey)
		}
		if len(env.sharing.calls) != 1 || env.sharing.calls[0].vault != "v1" || env.sharing.calls[0].folder != "Docs" ||
			env.sharing.calls[0].label != "Anna Laptop" || env.sharing.calls[0].code != domainshare.NewReaderCode(reader.chain) {
			t.Fatalf("sharing calls = %+v", env.sharing.calls)
		}
		if len(env.relay.sendCalls) != 1 || env.relay.sendCalls[0].to != relay.Scanner || !bytes.Equal(env.relay.sendCalls[0].channelID, channelID[:]) {
			t.Fatalf("sendCalls = %+v", env.relay.sendCalls)
		}
		plain, err := hs.scannerCh.Open(env.relay.sendCalls[0].body)
		if err != nil {
			t.Fatalf("scanner Open = %v", err)
		}
		decoded, err := syncformat.New().DecodeLinkMessage(plain)
		if err != nil || decoded.Kind != domainshare.MessageApproved || decoded.Invitation != "invited-token" {
			t.Fatalf("decoded message = (%+v, %v)", decoded, err)
		}
		if len(env.relay.closeCalls) != 1 || !bytes.Equal(env.relay.closeCalls[0], channelID[:]) {
			t.Fatalf("closeCalls = %+v", env.relay.closeCalls)
		}
		if len(env.hub.tasks) != 0 {
			t.Fatalf("queued retry tasks = %d, want 0", len(env.hub.tasks))
		}
	})

	t.Run("addReader retries with tagged label on ErrChangedIdentity and releases on failure", func(t *testing.T) {
		t.Parallel()
		// Long fingerprint (> 6 chars) truncated to fingerprintTag (6).
		envLong := newUnitEnv(owner)
		hsLong := buildUnitHandshake(t, channelID, envLong.deps.Server)
		pLong := &domainshare.LinkRequest{Chain: reader.chain, Name: "Laptop", Fingerprint: "000000111111"}
		oLong := &offer{id: channelID[:], vault: "v1", folder: "Docs", expiresAt: envLong.clock.now.Add(time.Hour), channel: hsLong.displayerCh, request: pLong}
		envLong.hub.offers[key] = oLong
		envLong.sharing.shareFn = func(_ context.Context, _ domain.VaultID, _, _, label string) (string, error) {
			if label == "Laptop" {
				return "", domainshare.ErrChangedIdentity
			}
			return "retried-invite", nil
		}
		if err := NewApprove(envLong.deps, envLong.hub).Execute(t.Context(), key, "000000111111"); err != nil {
			t.Fatalf("long fp retry err = %v", err)
		}
		if len(envLong.sharing.calls) != 2 || envLong.sharing.calls[1].label != "Laptop (000000)" {
			t.Fatalf("long fp labels = %+v, want second label 'Laptop (000000)'", envLong.sharing.calls)
		}

		// Short fingerprint (< 6 chars) uses full fingerprint without out-of-bounds panic.
		envShort := newUnitEnv(owner)
		hsShort := buildUnitHandshake(t, channelID, envShort.deps.Server)
		pShort := &domainshare.LinkRequest{Chain: reader.chain, Name: "Phone", Fingerprint: "XYZ"}
		oShort := &offer{id: channelID[:], vault: "v1", folder: "Docs", expiresAt: envShort.clock.now.Add(time.Hour), channel: hsShort.displayerCh, request: pShort}
		envShort.hub.offers[key] = oShort
		envShort.sharing.shareFn = func(_ context.Context, _ domain.VaultID, _, _, label string) (string, error) {
			if label == "Phone" {
				return "", domainshare.ErrChangedIdentity
			}
			return "", sentinel
		}
		if err := NewApprove(envShort.deps, envShort.hub).Execute(t.Context(), key, "XYZ"); !errors.Is(err, sentinel) {
			t.Fatalf("short fp retry fail err = %v, want %v", err, sentinel)
		}
		if len(envShort.sharing.calls) != 2 || envShort.sharing.calls[1].label != "Phone (XYZ)" {
			t.Fatalf("short fp labels = %+v, want second label 'Phone (XYZ)'", envShort.sharing.calls)
		}
		if oShort.isRequestBusy || oShort.isDone {
			t.Fatalf("after ShareWithReader error: isBusy=%v isDone=%v, want false/false", oShort.isRequestBusy, oShort.isDone)
		}
	})

	t.Run("sendAnswer handles SendMessage error, ErrChannelGone on close, and schedules retryCloseChannel on close error", func(t *testing.T) {
		t.Parallel()
		hs := buildUnitHandshake(t, channelID, "https://sync.example.com")

		// SendMessage error propagates.
		envSendErr := newUnitEnv(owner)
		envSendErr.relay.sendFn = func(_ context.Context, _ []byte, _ relay.Side, _ []byte) (uint32, error) {
			return 0, sentinel
		}
		o1 := &offer{id: channelID[:], expiresAt: envSendErr.clock.now.Add(time.Hour), channel: hs.displayerCh, request: &domainshare.LinkRequest{Chain: reader.chain, Name: "A", Fingerprint: "FP"}}
		envSendErr.hub.offers[key] = o1
		if err := NewApprove(envSendErr.deps, envSendErr.hub).Execute(t.Context(), key, "FP"); !errors.Is(err, sentinel) {
			t.Fatalf("SendMessage err = %v, want %v", err, sentinel)
		}
		if len(envSendErr.relay.closeCalls) != 0 {
			t.Fatalf("closeCalls = %d, want 0 after SendMessage error", len(envSendErr.relay.closeCalls))
		}

		// CloseChannel ErrChannelGone treated as nil with no retry queued.
		envCloseOK := newUnitEnv(owner)
		envCloseOK.relay.closeFn = func(_ context.Context, _ []byte) error { return relay.ErrChannelGone }
		o2 := &offer{id: channelID[:], expiresAt: envCloseOK.clock.now.Add(time.Hour), channel: hs.displayerCh, request: &domainshare.LinkRequest{Chain: reader.chain, Name: "A", Fingerprint: "FP"}}
		envCloseOK.hub.offers[key] = o2
		if err := NewApprove(envCloseOK.deps, envCloseOK.hub).Execute(t.Context(), key, "FP"); err != nil {
			t.Fatalf("CloseChannel ErrChannelGone err = %v, want nil", err)
		}
		if len(envCloseOK.hub.tasks) != 0 {
			t.Fatalf("queued tasks = %d, want 0", len(envCloseOK.hub.tasks))
		}

		// CloseChannel generic error still returns nil and queues retryCloseChannel task.
		envCloseRetry := newUnitEnv(owner)
		envCloseRetry.relay.closeFn = func(_ context.Context, _ []byte) error { return sentinel }
		o3 := &offer{id: channelID[:], expiresAt: envCloseRetry.clock.now.Add(time.Hour), channel: hs.displayerCh, request: &domainshare.LinkRequest{Chain: reader.chain, Name: "A", Fingerprint: "FP"}}
		envCloseRetry.hub.offers[key] = o3
		if err := NewApprove(envCloseRetry.deps, envCloseRetry.hub).Execute(t.Context(), key, "FP"); err != nil {
			t.Fatalf("CloseChannel retry err = %v, want nil", err)
		}
		if len(envCloseRetry.hub.tasks) != 1 {
			t.Fatalf("queued tasks = %d, want 1", len(envCloseRetry.hub.tasks))
		}
		(<-envCloseRetry.hub.tasks)(t.Context())
		if len(envCloseRetry.relay.closeCalls) < 2 {
			t.Fatalf("closeCalls = %d, want the queued task to close the channel again", len(envCloseRetry.relay.closeCalls))
		}
	})
}

func TestRetryCloseChannel_BackoffAndStopConditions(t *testing.T) {
	t.Parallel()
	owner := newUnitPerson(t)
	channelID := [idSize]byte{1, 2, 3, 4}
	sentinel := errors.New("close failed")
	wantAllDelays := []time.Duration{retryAfter, 2 * retryAfter, 4 * retryAfter}

	t.Run("stops after first successful retry", func(t *testing.T) {
		t.Parallel()
		env := newUnitEnv(owner)
		newOffers(env.deps, env.hub).retryCloseChannel(t.Context(), &offer{id: channelID[:]})
		if !slices.Equal(env.clock.waits, []time.Duration{retryAfter}) || len(env.relay.closeCalls) != 1 {
			t.Fatalf("waits=%v closeCalls=%d", env.clock.waits, len(env.relay.closeCalls))
		}
	})

	t.Run("uses exponential backoff across all three attempts when closing keeps failing or ends with ErrChannelGone", func(t *testing.T) {
		t.Parallel()
		envFail := newUnitEnv(owner)
		envFail.relay.closeFn = func(_ context.Context, _ []byte) error { return sentinel }
		newOffers(envFail.deps, envFail.hub).retryCloseChannel(t.Context(), &offer{id: channelID[:]})
		if !slices.Equal(envFail.clock.waits, wantAllDelays) || len(envFail.relay.closeCalls) != 3 {
			t.Fatalf("all-fail waits=%v closeCalls=%d", envFail.clock.waits, len(envFail.relay.closeCalls))
		}

		envSecond := newUnitEnv(owner)
		calls := 0
		envSecond.relay.closeFn = func(_ context.Context, _ []byte) error {
			calls++
			if calls == 1 {
				return sentinel
			}
			return relay.ErrChannelGone
		}
		newOffers(envSecond.deps, envSecond.hub).retryCloseChannel(t.Context(), &offer{id: channelID[:]})
		if !slices.Equal(envSecond.clock.waits, wantAllDelays[:2]) || len(envSecond.relay.closeCalls) != 2 {
			t.Fatalf("second-ok waits=%v closeCalls=%d", envSecond.clock.waits, len(envSecond.relay.closeCalls))
		}
	})

	t.Run("stops immediately if Clock.Wait returns error", func(t *testing.T) {
		t.Parallel()
		env := newUnitEnv(owner)
		env.clock.waitFn = func(_ context.Context, _ time.Duration) error { return context.Canceled }
		newOffers(env.deps, env.hub).retryCloseChannel(t.Context(), &offer{id: channelID[:]})
		if len(env.clock.waits) != 1 || len(env.relay.closeCalls) != 0 {
			t.Fatalf("wait-err waits=%v closeCalls=%d", env.clock.waits, len(env.relay.closeCalls))
		}
	})
}

func TestDeclineAndRevoke_Execute(t *testing.T) {
	t.Parallel()
	owner := newUnitPerson(t)
	channelID := [idSize]byte{31, 32, 33, 34, 35, 36, 37, 38, 39, 40, 41, 42, 43, 44, 45, 46}
	key := hex.EncodeToString(channelID[:])
	sentinel := errors.New("relay error")

	t.Run("Decline validates claim, marks done, clears health, sends MessageDeclined, and releases busy", func(t *testing.T) {
		t.Parallel()
		env := newUnitEnv(owner)
		if err := NewDecline(env.deps, env.hub).Execute(t.Context(), "missing"); !errors.Is(err, domainshare.ErrUnknownRequest) {
			t.Fatalf("missing decline err = %v, want ErrUnknownRequest", err)
		}

		hs := buildUnitHandshake(t, channelID, env.deps.Server)
		p := &domainshare.LinkRequest{Name: "Phone", Fingerprint: "FP"}
		o := &offer{id: channelID[:], expiresAt: env.clock.now.Add(time.Hour), channel: hs.displayerCh, request: p}
		env.hub.offers[key] = o

		if err := NewDecline(env.deps, env.hub).Execute(t.Context(), key); err != nil {
			t.Fatalf("Decline = %v, want nil", err)
		}
		if !o.isDone || o.isRequestBusy {
			t.Fatalf("after decline: isDone=%v isBusy=%v, want true/false", o.isDone, o.isRequestBusy)
		}
		if len(env.health.cleared) != 1 || env.health.cleared[0] != HealthKey {
			t.Fatalf("health cleared = %v", env.health.cleared)
		}
		if len(env.relay.sendCalls) != 1 || env.relay.sendCalls[0].to != relay.Scanner {
			t.Fatalf("sendCalls = %+v", env.relay.sendCalls)
		}
		plain, err := hs.scannerCh.Open(env.relay.sendCalls[0].body)
		if err != nil {
			t.Fatalf("scanner Open = %v", err)
		}
		decoded, err := syncformat.New().DecodeLinkMessage(plain)
		if err != nil || decoded.Kind != domainshare.MessageDeclined || decoded.Invitation != "" {
			t.Fatalf("decoded declined = (%+v, %v)", decoded, err)
		}
		if len(env.relay.closeCalls) != 1 {
			t.Fatalf("closeCalls = %d, want 1", len(env.relay.closeCalls))
		}
	})

	t.Run("Decline propagates SendMessage error and still releases busy", func(t *testing.T) {
		t.Parallel()
		env := newUnitEnv(owner)
		hs := buildUnitHandshake(t, channelID, env.deps.Server)
		env.relay.sendFn = func(_ context.Context, _ []byte, _ relay.Side, _ []byte) (uint32, error) {
			return 0, sentinel
		}
		p := &domainshare.LinkRequest{Name: "Phone", Fingerprint: "FP"}
		o := &offer{id: channelID[:], expiresAt: env.clock.now.Add(time.Hour), channel: hs.displayerCh, request: p}
		env.hub.offers[key] = o

		if err := NewDecline(env.deps, env.hub).Execute(t.Context(), key); !errors.Is(err, sentinel) {
			t.Fatalf("Decline send err = %v, want %v", err, sentinel)
		}
		if o.isRequestBusy {
			t.Fatal("Decline must release isBusy even on send error")
		}
	})

	t.Run("Revoke rejects unknown/done, marks done, clears health, and maps CloseChannel results", func(t *testing.T) {
		t.Parallel()
		env := newUnitEnv(owner)
		if err := NewRevoke(env.deps, env.hub).Execute(t.Context(), "missing"); !errors.Is(err, domainshare.ErrUnknownRequest) {
			t.Fatalf("missing revoke err = %v, want ErrUnknownRequest", err)
		}

		env.hub.offers["done"] = &offer{id: channelID[:], isDone: true}
		if err := NewRevoke(env.deps, env.hub).Execute(t.Context(), "done"); !errors.Is(err, domainshare.ErrUnknownRequest) {
			t.Fatalf("done revoke err = %v, want ErrUnknownRequest", err)
		}

		o1 := &offer{id: channelID[:], request: &domainshare.LinkRequest{Name: "Phone"}}
		env.hub.offers["active-1"] = o1
		env.relay.closeFn = func(_ context.Context, _ []byte) error { return relay.ErrChannelGone }
		if err := NewRevoke(env.deps, env.hub).Execute(t.Context(), "active-1"); err != nil {
			t.Fatalf("revoke ErrChannelGone err = %v, want nil", err)
		}
		if !o1.isDone || len(env.health.cleared) != 1 || env.health.cleared[0] != HealthKey {
			t.Fatalf("after revoke: isDone=%v cleared=%v", o1.isDone, env.health.cleared)
		}

		o2 := &offer{id: channelID[:]}
		env.hub.offers["active-2"] = o2
		env.relay.closeFn = func(_ context.Context, _ []byte) error { return sentinel }
		if err := NewRevoke(env.deps, env.hub).Execute(t.Context(), "active-2"); !errors.Is(err, sentinel) {
			t.Fatalf("revoke close err = %v, want %v", err, sentinel)
		}
		if !o2.isDone {
			t.Fatal("o2 must be marked done before closing")
		}
	})
}

func TestIsSameFingerprint(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name      string
		confirmed string
		wanted    string
		want      bool
	}{
		{name: "both empty is false", confirmed: "", wanted: "", want: false},
		{name: "empty confirmed is false", confirmed: "", wanted: "AB CD", want: false},
		{name: "normalized case and spaces match", confirmed: "  ab   cd  ", wanted: "AB CD", want: true},
		{name: "different values do not match", confirmed: "AB CE", wanted: "AB CD", want: false},
	}
	for _, tc := range cases {
		if got := isSameFingerprint(tc.confirmed, tc.wanted); got != tc.want {
			t.Errorf("%s: isSameFingerprint(%q, %q) = %v, want %v", tc.name, tc.confirmed, tc.wanted, got, tc.want)
		}
	}
}
