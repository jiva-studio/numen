package chaincourier

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/account"
	"github.com/jiva-studio/numen/plugins/account/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/account/backend/ports"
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
