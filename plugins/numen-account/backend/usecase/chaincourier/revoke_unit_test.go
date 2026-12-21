package chaincourier

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/account"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/ports"
)

func getPhone() []byte { return []byte("phone-sign-key") }

type fakeRevokes struct {
	boundaries []ports.LogPosition
	endErr     error
	boundsErr  error
	ended      [][]byte
	asked      int
}

func (f *fakeRevokes) EndDeviceSessions(_ context.Context, device []byte) error {
	f.ended = append(f.ended, bytes.Clone(device))
	return f.endErr
}

func (f *fakeRevokes) GetRevokeBoundaries(context.Context, []byte) ([]ports.LogPosition, error) {
	f.asked++
	return f.boundaries, f.boundsErr
}

func newRevoke(core *fakeChainCore, chain *fakeChain, revokes *fakeRevokes) *Publish {
	return NewPublish(Deps{Core: core, Chain: chain, Revokes: revokes})
}

func getRevokePending(progress account.RevokeProgress, isReady, isBounded bool) account.ChainPublish {
	return account.ChainPublish{
		IsPending: true, Chain: []byte("revoke-chain"), RevokedDevice: getPhone(), IsReady: isReady, IsBounded: isBounded, Progress: progress,
	}
}

func listProgress(core *fakeChainCore) []account.RevokeProgress {
	var out []account.RevokeProgress
	for _, one := range core.progress {
		out = append(out, one.progress)
	}
	return out
}

func TestPublish_EndsTheSessionsOfTheRemovedDeviceBeforeAnyPluginAnswered(t *testing.T) {
	t.Parallel()
	core, chain, revokes := &fakeChainCore{pending: getRevokePending(0, false, false)}, &fakeChain{}, &fakeRevokes{}

	isPublished, err := newRevoke(core, chain, revokes).Execute(t.Context())

	if err != nil || isPublished {
		t.Fatalf("Execute = %v, %v; want nothing published while the plugins have not answered", isPublished, err)
	}
	if len(revokes.ended) != 1 || !bytes.Equal(revokes.ended[0], getPhone()) || !slices.Equal(listProgress(core), []account.RevokeProgress{account.RevokeSignedOut}) {
		t.Errorf("ended = %q, progress = %v; want the sessions of the phone ended and the device signed out", revokes.ended, listProgress(core))
	}
	if chain.appendCalls != 0 {
		t.Errorf("appended %d chains, want none", chain.appendCalls)
	}
}

func TestPublish_SignsOutADeviceTheServerNoLongerLists(t *testing.T) {
	t.Parallel()
	core, revokes := &fakeChainCore{pending: getRevokePending(0, false, false)}, &fakeRevokes{endErr: session.ErrNoDevice}

	if _, err := newRevoke(core, &fakeChain{}, revokes).Execute(t.Context()); err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(listProgress(core), []account.RevokeProgress{account.RevokeSignedOut}) {
		t.Errorf("progress = %v, want signed out", listProgress(core))
	}
}

func TestPublish_SendsARevokeNoPluginBoundedWhenTheServerNamesNoLogOfTheDevice(t *testing.T) {
	t.Parallel()
	core, chain, revokes := &fakeChainCore{pending: getRevokePending(account.RevokeSignedOut, true, false)}, &fakeChain{}, &fakeRevokes{}

	isPublished, err := newRevoke(core, chain, revokes).Execute(t.Context())

	if err != nil || !isPublished || chain.appendCalls != 1 || !bytes.Equal(chain.appended[0], []byte("revoke-chain")) {
		t.Fatalf("Execute = %v, %v with %d appends; want the revoke sent", isPublished, err, chain.appendCalls)
	}
	if len(core.putReports) != 1 || !core.putReports[0].accepted {
		t.Errorf("reports = %+v, want the revoke reported as accepted", core.putReports)
	}
}

func TestPublish_DelaysARevokeNoPluginBoundedWhenTheServerNamesALogOfTheDevice(t *testing.T) {
	t.Parallel()
	core, chain := &fakeChainCore{pending: getRevokePending(account.RevokeSignedOut, true, false)}, &fakeChain{}
	revokes := &fakeRevokes{boundaries: []ports.LogPosition{{Log: []byte("catalog"), Version: 4, Hash: [32]byte{1}}}}

	isPublished, err := newRevoke(core, chain, revokes).Execute(t.Context())

	if err != nil || isPublished || chain.appendCalls != 0 {
		t.Fatalf("Execute = %v, %v with %d appends; want the revoke held", isPublished, err, chain.appendCalls)
	}
	if !slices.Equal(listProgress(core), []account.RevokeProgress{account.RevokeHeld}) {
		t.Errorf("progress = %v, want held", listProgress(core))
	}
}

func TestPublish_AsksTheServerNothingForAHeldRevoke(t *testing.T) {
	t.Parallel()
	core, chain, revokes := &fakeChainCore{pending: getRevokePending(account.RevokeHeld, true, false)}, &fakeChain{}, &fakeRevokes{}

	if _, err := newRevoke(core, chain, revokes).Execute(t.Context()); err != nil {
		t.Fatal(err)
	}

	if revokes.asked != 0 || chain.appendCalls != 0 || len(core.progress) != 0 {
		t.Errorf("asked %d times, %d appends, progress %v; want nothing until a plugin answers", revokes.asked, chain.appendCalls, core.progress)
	}
}

func TestPublish_SendsABoundedRevokeWithoutAskingTheServerForLogs(t *testing.T) {
	t.Parallel()
	core, chain, revokes := &fakeChainCore{pending: getRevokePending(account.RevokeHeld, true, true)}, &fakeChain{}, &fakeRevokes{}

	isPublished, err := newRevoke(core, chain, revokes).Execute(t.Context())

	if err != nil || !isPublished || chain.appendCalls != 1 || revokes.asked != 0 {
		t.Errorf("Execute = %v, %v, %d appends, %d asks; want the revoke sent as the plugins signed it", isPublished, err, chain.appendCalls, revokes.asked)
	}
}

func TestPublish_AsksForAnswersAgainWhenTheServerFindsABoundaryStale(t *testing.T) {
	t.Parallel()
	core, chain := &fakeChainCore{pending: getRevokePending(account.RevokeSignedOut, true, true)}, &fakeChain{appendErr: session.ErrRevokeBoundaryStale}

	isPublished, err := newRevoke(core, chain, &fakeRevokes{}).Execute(t.Context())

	if err != nil || isPublished || !slices.Equal(listProgress(core), []account.RevokeProgress{account.RevokeBoundaryStale}) {
		t.Errorf("Execute = %v, %v, progress %v; want the boundaries reported stale", isPublished, err, listProgress(core))
	}
}

func TestPublish_EndsARevokeTheServerRefusesWithTheReason(t *testing.T) {
	t.Parallel()
	refused := errors.New(strings.Repeat("refused ", 100))
	core, chain := &fakeChainCore{pending: getRevokePending(account.RevokeSignedOut, true, true)}, &fakeChain{appendErr: refused}

	_, err := newRevoke(core, chain, &fakeRevokes{}).Execute(t.Context())

	if !errors.Is(err, refused) || len(core.progress) != 1 || core.progress[0].progress != account.RevokeFailed {
		t.Fatalf("Execute = %v, progress %+v; want the revoke failed", err, core.progress)
	}
	if got := len([]rune(core.progress[0].detail)); got != maxDetail {
		t.Errorf("the reason has %d characters, want it cut to %d", got, maxDetail)
	}
}

func TestPublish_KeepsARevokeWhileTheServerIsAway(t *testing.T) {
	t.Parallel()
	core, chain := &fakeChainCore{pending: getRevokePending(account.RevokeSignedOut, true, true)}, &fakeChain{appendErr: session.ErrUnreachable}

	_, err := newRevoke(core, chain, &fakeRevokes{}).Execute(t.Context())

	if !errors.Is(err, session.ErrUnreachable) || len(core.progress) != 0 {
		t.Errorf("Execute = %v, progress %+v; want the error and the revoke kept", err, core.progress)
	}
}

func TestPublish_KeepsTheLengthOfALongerChainTheCoreNamed(t *testing.T) {
	t.Parallel()
	core := &fakeChainCore{pending: account.ChainPublish{StaleChainLength: 7}}
	publish := newRevoke(core, &fakeChain{}, &fakeRevokes{})

	if _, err := publish.Execute(t.Context()); err != nil {
		t.Fatal(err)
	}

	if got := publish.GetStaleChainLength(); got != 7 {
		t.Errorf("GetStaleChainLength = %d, want 7", got)
	}
}

func TestPublish_EndsARevokeWhoseDeviceTheServerCannotSignOut(t *testing.T) {
	t.Parallel()
	rejected := errors.New("the server rejected to end the sessions")
	core, chain := &fakeChainCore{pending: getRevokePending(0, true, true)}, &fakeChain{}

	isPublished, err := newRevoke(core, chain, &fakeRevokes{endErr: rejected}).Execute(t.Context())

	if !errors.Is(err, rejected) || isPublished || chain.appendCalls != 0 {
		t.Fatalf("Execute = %v, %v with %d appends; want the server error and nothing sent", isPublished, err, chain.appendCalls)
	}
	if !slices.Equal(listProgress(core), []account.RevokeProgress{account.RevokeFailed}) {
		t.Errorf("progress = %v, want failed", listProgress(core))
	}
}

func TestPublish_EndsARevokeWhenTheServerCannotNameTheLogsOfTheDevice(t *testing.T) {
	t.Parallel()
	rejected := errors.New("the server rejected to name the logs")
	core, chain := &fakeChainCore{pending: getRevokePending(account.RevokeSignedOut, true, false)}, &fakeChain{}

	isPublished, err := newRevoke(core, chain, &fakeRevokes{boundsErr: rejected}).Execute(t.Context())

	if !errors.Is(err, rejected) || isPublished || chain.appendCalls != 0 {
		t.Fatalf("Execute = %v, %v with %d appends; want the server error and nothing sent", isPublished, err, chain.appendCalls)
	}
	if !slices.Equal(listProgress(core), []account.RevokeProgress{account.RevokeFailed}) {
		t.Errorf("progress = %v, want failed", listProgress(core))
	}
}

func TestPublish_ReportsTheChainOfTheServerWhenAnotherDeviceAppendedBeforeTheRevoke(t *testing.T) {
	t.Parallel()
	core := &fakeChainCore{pending: getRevokePending(account.RevokeSignedOut, true, true)}
	chain := &fakeChain{appendErr: session.ChainStaleError{Head: []byte("chain-of-the-server")}}

	isPublished, err := newRevoke(core, chain, &fakeRevokes{}).Execute(t.Context())

	if err != nil || !isPublished || len(core.progress) != 0 {
		t.Fatalf("Execute = %v, %v, progress %+v; want the stale chain reported", isPublished, err, core.progress)
	}
	if len(core.putReports) != 1 || core.putReports[0].accepted || !bytes.Equal(core.putReports[0].latest, []byte("chain-of-the-server")) {
		t.Errorf("reports = %+v, want the chain of the server", core.putReports)
	}
}

func TestPublish_ReportsARejectedRevokeAsNotPublished(t *testing.T) {
	t.Parallel()
	core, chain := &fakeChainCore{pending: getRevokePending(account.RevokeSignedOut, true, true)}, &fakeChain{appendErr: errors.New("the chain does not verify")}

	if isPublished, err := newRevoke(core, chain, &fakeRevokes{}).Execute(t.Context()); isPublished {
		t.Errorf("Execute of a rejected revoke = published, %v; want not published", err)
	}
}

func TestPublish_TruncatesTheReasonOfAFailedRevokeTo500Characters(t *testing.T) {
	t.Parallel()
	for length, want := range map[int]int{499: 499, 500: 500, 501: 500} {
		core := &fakeChainCore{pending: getRevokePending(account.RevokeSignedOut, true, true)}
		chain := &fakeChain{appendErr: errors.New(strings.Repeat("é", length))}

		if _, err := newRevoke(core, chain, &fakeRevokes{}).Execute(t.Context()); err == nil {
			t.Fatal("Execute of a rejected revoke = nil, want the server error")
		}

		if got := len([]rune(core.progress[0].detail)); got != want {
			t.Errorf("a reason of %d characters is kept as %d, want %d", length, got, want)
		}
	}
}

func TestPublish_KeepsARevokeForAFailureThatPasses(t *testing.T) {
	t.Parallel()
	for name, failure := range map[string]error{
		"an unreachable server": session.ErrUnreachable,
		"a limit of the server": session.RateLimitedError{RetryAfter: time.Minute},
		"a rejected sign-in":    session.ErrUnauthenticated,
		"another version":       session.ErrUpdateRequired,
		"no identity":           session.ErrNoIdentity,
		"no server":             session.ErrNoServer,
		"a revoked device":      session.DeviceRevokedError{Chain: []byte("chain-without-this-device")},
		"a canceled call":       context.Canceled,
		"a call out of time":    context.DeadlineExceeded,
	} {
		core := &fakeChainCore{pending: getRevokePending(account.RevokeSignedOut, true, true)}
		chain := &fakeChain{appendErr: fmt.Errorf("append: %w", failure)}

		_, err := newRevoke(core, chain, &fakeRevokes{}).Execute(t.Context())

		if err == nil || len(core.progress) != 0 {
			t.Errorf("%s: Execute = %v, progress %+v; want the error and the revoke kept", name, err, core.progress)
		}
	}
}

type countingChooser struct{ count int }

func (c *countingChooser) Execute(context.Context) error {
	c.count++
	return nil
}

func TestPublish_ChoosesTheServerOnlyForAPendingChain(t *testing.T) {
	t.Parallel()
	idle, pending := &countingChooser{}, &countingChooser{}

	_, idleErr := NewPublish(Deps{Core: &fakeChainCore{}, Chain: &fakeChain{}, Choose: idle}).Execute(t.Context())
	linked := account.ChainPublish{IsPending: true, IsReady: true, Chain: []byte("linked-chain")}
	_, pendingErr := NewPublish(Deps{Core: &fakeChainCore{pending: linked}, Chain: &fakeChain{}, Choose: pending}).Execute(t.Context())

	if idleErr != nil || pendingErr != nil || idle.count != 0 || pending.count != 1 {
		t.Errorf("choices %d with nothing pending and %d for a link (%v, %v); want 0 and 1", idle.count, pending.count, idleErr, pendingErr)
	}
}

func TestAdopt_AdoptsTheChainSentWithARevokedSignIn(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, time.November, 24, 12, 0, 0, 0, time.UTC)
	fx := newTestChainFixture(t, at, "A", "B")
	fx.addAt(t, fx.recovery, "A", at)
	own := fx.chain.Bytes()
	refused := session.DeviceRevokedError{Chain: []byte("chain-without-this-device"), Cause: errFakeChain}
	core := &fakeChainCore{}
	uc := NewAdopt(Deps{
		Identity: &fakeIdentity{pub: session.Identity{Chain: own, DeviceSignKey: fx.devices["A"].Public().Sign}},
		Chain:    &fakeChain{getErr: refused},
		Core:     core,
	})

	adopted, err := uc.Execute(t.Context())

	if !adopted || !errors.As(err, new(session.DeviceRevokedError)) || len(core.adoptedChains) != 1 || !bytes.Equal(core.adoptedChains[0], refused.Chain) {
		t.Errorf("Execute = %v, %v, adopted %q; want the chain of the refusal given to the core and the refusal returned", adopted, err, core.adoptedChains)
	}
}

// failingChooser cannot record the choice of the account server.
type failingChooser struct{ err error }

func (c failingChooser) Execute(context.Context) error { return c.err }

func TestPublish_SendsNothingWhenTheChoiceCannotBeRecorded(t *testing.T) {
	t.Parallel()
	readOnly := errors.New("the data folder is read-only")
	chain := &fakeChain{}
	linked := account.ChainPublish{IsPending: true, IsReady: true, Chain: []byte("linked-chain")}

	isPublished, err := NewPublish(Deps{Core: &fakeChainCore{pending: linked}, Chain: chain, Choose: failingChooser{err: readOnly}}).Execute(t.Context())

	if !errors.Is(err, readOnly) || isPublished || chain.appendCalls != 0 {
		t.Errorf("Execute = %v, %v after %d appends; want the failure of the choice and nothing sent", isPublished, err, chain.appendCalls)
	}
}

func TestAdopt_AdoptsOnlyAChainThatARevokedSignInCarries(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, time.November, 24, 12, 0, 0, 0, time.UTC)
	fx := newTestChainFixture(t, at, "A")
	fx.addAt(t, fx.recovery, "A", at)
	own := session.Identity{Chain: fx.chain.Bytes(), DeviceSignKey: fx.devices["A"].Public().Sign}
	for name, one := range map[string]struct {
		chain     []byte
		isAdopted bool
	}{
		"a refusal without a chain":    {chain: nil, isAdopted: false},
		"a refusal with a short chain": {chain: []byte("c"), isAdopted: true},
	} {
		refused := session.DeviceRevokedError{Chain: one.chain, Cause: errFakeChain}
		core := &fakeChainCore{}
		uc := NewAdopt(Deps{Identity: &fakeIdentity{pub: own}, Chain: &fakeChain{getErr: refused}, Core: core})

		adopted, err := uc.Execute(t.Context())

		if adopted != one.isAdopted || !errors.As(err, new(session.DeviceRevokedError)) || (len(core.adoptedChains) == 1) != one.isAdopted {
			t.Errorf("%s: Execute = %v, %v with %d chains given to the core; want adopted %v and the refusal returned", name, adopted, err, len(core.adoptedChains), one.isAdopted)
		}
	}
}

func TestAdopt_ReportsNoAdoptionWhenTheCoreRefusesTheChainOfARevokedSignIn(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, time.November, 24, 12, 0, 0, 0, time.UTC)
	fx := newTestChainFixture(t, at, "A")
	fx.addAt(t, fx.recovery, "A", at)
	refused := session.DeviceRevokedError{Chain: []byte("chain-without-this-device"), Cause: errFakeChain}
	uc := NewAdopt(Deps{
		Identity: &fakeIdentity{pub: session.Identity{Chain: fx.chain.Bytes(), DeviceSignKey: fx.devices["A"].Public().Sign}},
		Chain:    &fakeChain{getErr: refused},
		Core:     &fakeChainCore{adoptErr: errFakeCore},
	})

	adopted, err := uc.Execute(t.Context())

	if adopted || !errors.Is(err, errFakeCore) || !errors.As(err, new(session.DeviceRevokedError)) {
		t.Errorf("Execute = %v, %v; want no adoption with the failure of the core and the refusal", adopted, err)
	}
}

func TestPublish_KeepsAReasonThatFitsByteForByte(t *testing.T) {
	t.Parallel()
	reason := strings.Repeat("r", maxDetail-1) + "\xff"
	core, chain := &fakeChainCore{pending: getRevokePending(account.RevokeSignedOut, true, true)}, &fakeChain{appendErr: errors.New(reason)}

	if _, err := newRevoke(core, chain, &fakeRevokes{}).Execute(t.Context()); err == nil {
		t.Fatal("Execute of a refused revoke succeeded, want the refusal")
	}

	if len(core.progress) != 1 || core.progress[0].detail != reason {
		t.Errorf("progress = %+v, want the reason of %d characters as the server sent it", core.progress, maxDetail)
	}
}
