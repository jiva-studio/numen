package syncchoice_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncchoice"
)

type stubCleared struct {
	isCleared bool
	err       error
}

func (s stubCleared) IsCleared(context.Context, string) (bool, error) { return s.isCleared, s.err }

func getPublic(device *stacktest.Device) session.Identity {
	record, chain := device.GetIdentity()
	return session.Identity{AccountFingerprint: "acct-1", DeviceSignKey: record.Device.SignerKey(), Chain: chain.Bytes()}
}

func TestGetChoice_CountsARestoreToAnExistingAccountAsTheChoiceUntilItIsCleared(t *testing.T) {
	first := stacktest.NewDevice(t)
	created := getPublic(first)
	restored := getPublic(first.AddDevice(t))
	boom := errors.New("boom")

	for name, one := range map[string]struct {
		identity session.Identity
		cleared  syncchoice.ClearedChoices
		want     bool
		wantErr  error
	}{
		"an identity created on this device":          {identity: created, cleared: stubCleared{}, want: false},
		"an identity restored from the words":         {identity: restored, cleared: stubCleared{}, want: true},
		"a restored identity with the choice cleared": {identity: restored, cleared: stubCleared{isCleared: true}, want: false},
		"a restored identity, the file unreadable":    {identity: restored, cleared: stubCleared{err: boom}, want: false, wantErr: boom},
		"a restored identity, nothing to ask":         {identity: restored, cleared: nil, want: false},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := syncchoice.NewGetChoice(syncchoice.GetDeps{
				Identity: stubIdentity{id: one.identity}, Choice: &stubChoice{}, Cleared: one.cleared,
			}).Execute(t.Context())

			if got != one.want || !errors.Is(err, one.wantErr) {
				t.Errorf("Execute = (%v, %v), want (%v, %v)", got, err, one.want, one.wantErr)
			}
		})
	}
}

func TestGetChoice_ReturnsTheErrorOfAChainThatDoesNotParse(t *testing.T) {
	isChosen, err := syncchoice.NewGetChoice(syncchoice.GetDeps{
		Identity: stubIdentity{id: session.Identity{AccountFingerprint: "acct-1", Chain: []byte("noise")}}, Choice: &stubChoice{}, Cleared: stubCleared{},
	}).Execute(t.Context())

	if isChosen || err == nil {
		t.Errorf("Execute = (%v, %v), want an error and no choice", isChosen, err)
	}
}
