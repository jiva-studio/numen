package syncchoice_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/choicefile"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncchoice"
)

type brokenRestored struct{ err error }

func (r brokenRestored) ChooseRestored(context.Context, string, []byte) error { return r.err }

func newChoices(t *testing.T) *choicefile.File {
	t.Helper()
	dir := t.TempDir()
	return choicefile.New(func() (string, error) { return dir, nil })
}

func expectChoice(t *testing.T, device session.Identity, choices *choicefile.Choices, want bool, when string) {
	t.Helper()
	got, err := syncchoice.NewGetChoice(syncchoice.GetDeps{
		Identity: stubIdentity{id: device}, Choice: choices, Restored: choices,
	}).Execute(t.Context())
	if err != nil || got != want {
		t.Errorf("%s: Execute = (%v, %v), want %v", when, got, err, want)
	}
}

func getPublic(device *stacktest.Device) session.Identity {
	record, chain := device.GetIdentity()
	return session.Identity{AccountFingerprint: "acct-1", DeviceSignKey: record.Device.SignerKey(), Chain: chain.Bytes()}
}

func TestGetChoice_CountsARestoreToAnExistingAccountAsTheChoiceOnce(t *testing.T) {
	first := stacktest.NewDevice(t)
	created := getPublic(first)
	restored, again := getPublic(first.AddDevice(t)), getPublic(first.AddDevice(t))
	file := newChoices(t)
	server, other := file.GetChoices("https://sync.example.org"), file.GetChoices("https://other.example.org")

	expectChoice(t, created, server, false, "an identity created on this device")
	expectChoice(t, restored, server, true, "an identity restored from the words")
	expectChoice(t, restored, server, true, "the same identity at the next read")
	expectChoice(t, restored, other, false, "the same identity at another server")
	if err := server.ForgetDeleted(t.Context(), restored.AccountFingerprint, []byte("device-1")); err != nil {
		t.Fatal(err)
	}
	expectChoice(t, restored, server, false, "the same identity after the choice was cleared")
	expectChoice(t, again, server, true, "another restore after the choice was cleared")
}

func TestGetChoice_ReturnsTheErrorOfAChoiceThatCannotBeRecorded(t *testing.T) {
	boom := errors.New("boom")

	isChosen, err := syncchoice.NewGetChoice(syncchoice.GetDeps{
		Identity: stubIdentity{id: getPublic(stacktest.NewDevice(t).AddDevice(t))}, Choice: &stubChoice{}, Restored: brokenRestored{err: boom},
	}).Execute(t.Context())

	if isChosen || !errors.Is(err, boom) {
		t.Errorf("Execute = (%v, %v), want the error and no choice", isChosen, err)
	}
}

func TestGetChoice_CountsNoRestoreWithNothingToRecordItIn(t *testing.T) {
	isChosen, err := syncchoice.NewGetChoice(syncchoice.GetDeps{
		Identity: stubIdentity{id: getPublic(stacktest.NewDevice(t).AddDevice(t))}, Choice: &stubChoice{}, Restored: nil,
	}).Execute(t.Context())

	if isChosen || err != nil {
		t.Errorf("Execute = (%v, %v), want no choice", isChosen, err)
	}
}

func TestGetChoice_ReturnsTheErrorOfAChainThatDoesNotParse(t *testing.T) {
	isChosen, err := syncchoice.NewGetChoice(syncchoice.GetDeps{
		Identity: stubIdentity{id: session.Identity{AccountFingerprint: "acct-1", Chain: []byte("noise")}}, Choice: &stubChoice{}, Restored: brokenRestored{},
	}).Execute(t.Context())

	if isChosen || err == nil {
		t.Errorf("Execute = (%v, %v), want an error and no choice", isChosen, err)
	}
}
