package account_test

import (
	"bytes"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/account"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/account/accounttest"
	"github.com/jiva-studio/numen/libs/shared/identity"
)

const otherKeeperID = "md.numen.tools.shares"

func TestGetChainPublish_HoldsARevokeUntilThePluginThatOwesAnAnswerGivesIt(t *testing.T) {
	fake, client, phone := newRevokingFake(t)
	fake.SetRevokeAnswerers(pluginID)

	owed, err := client.GetChainPublish(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if owed.IsReady || !owed.IsAnswerDue || !bytes.Equal(owed.RevokedDevice, phone.Sign) {
		t.Fatalf("before the answer GetChainPublish() = %+v, want a revoke of the phone that waits for the answer of this plugin", owed)
	}
	if _, err := client.PutRevokeBoundaries(t.Context(), phone.Sign, []account.LogPosition{{Log: []byte{0x01}, Version: 7, Hash: [32]byte{7}}}); err != nil {
		t.Fatal(err)
	}

	ready, err := client.GetChainPublish(t.Context())

	if err != nil || !ready.IsReady || !ready.IsBounded || ready.IsAnswerDue {
		t.Errorf("after the answer GetChainPublish() = %+v, %v, want a ready bounded revoke", ready, err)
	}
}

func TestDeclineRevoke_ReadiesTheRevokeWithoutBoundaries(t *testing.T) {
	fake, client, phone := newRevokingFake(t)
	fake.SetRevokeAnswerers(pluginID)

	if _, err := client.DeclineRevoke(t.Context(), phone.Sign); err != nil {
		t.Fatal(err)
	}

	pending, err := client.GetChainPublish(t.Context())
	if err != nil || !pending.IsReady || pending.IsBounded {
		t.Errorf("GetChainPublish() = %+v, %v, want a ready revoke no plugin bounded", pending, err)
	}
}

func TestGetChainPublish_WaitsForTheAnswerOfAnotherPlugin(t *testing.T) {
	fake, client, _ := newRevokingFake(t)
	fake.SetRevokeAnswerers(otherKeeperID)

	held, err := client.GetChainPublish(t.Context())
	if err != nil || held.IsReady || held.IsAnswerDue {
		t.Fatalf("GetChainPublish() = %+v, %v, want a revoke held for another plugin", held, err)
	}
	if err := fake.AnswerRevoke(otherKeeperID, []identity.LogPosition{{Log: []byte{0x01}, Version: 3, Hash: [32]byte{3}}}, false); err != nil {
		t.Fatal(err)
	}

	ready, err := client.GetChainPublish(t.Context())
	if err != nil || !ready.IsReady || !ready.IsBounded {
		t.Errorf("GetChainPublish() = %+v, %v, want the revoke ready with the boundaries of the other plugin", ready, err)
	}
}

func TestPutRevokeProgress_TellsTheHostWhereTheRevokeStands(t *testing.T) {
	fake, client, phone := newRevokingFake(t)

	if err := client.PutRevokeProgress(t.Context(), phone.Sign, account.RevokeSignedOut, ""); err != nil {
		t.Fatal(err)
	}
	if got := fake.ReadRevokeProgress(); got != account.RevokeSignedOut {
		t.Errorf("progress = %v, want signed out", got)
	}
	pending, err := client.GetChainPublish(t.Context())
	if err != nil || pending.Progress != account.RevokeSignedOut {
		t.Errorf("GetChainPublish().Progress = %v, %v, want signed out", pending.Progress, err)
	}
	if err := client.PutRevokeProgress(t.Context(), phone.Sign, account.RevokeFailed, "refused"); err != nil {
		t.Fatal(err)
	}
	if fake.IsRevokePending() || fake.GetRevokeFailure(phone.Sign) != "refused" {
		t.Errorf("after a failure the revoke is pending = %v with the reason %q, want it ended with the reason", fake.IsRevokePending(), fake.GetRevokeFailure(phone.Sign))
	}
}

func TestPutRevokeProgress_RefusesADeviceWhoseRevokeIsNotPending(t *testing.T) {
	fake, client, _ := newRevokingFake(t)

	err := client.PutRevokeProgress(t.Context(), fake.Public().DeviceSignKey, account.RevokeHeld, "")

	if err == nil {
		t.Error("the progress of a device with no pending revoke is taken, want a refusal")
	}
}

func TestPutChainStale_ShowsTheLengthUntilAChainIsAdopted(t *testing.T) {
	fake := accounttest.NewFake(t, pluginID)
	client := newClient(t, fake)
	length := fake.Public().ChainLength + 1

	if err := client.PutChainStale(t.Context(), length); err != nil {
		t.Fatal(err)
	}
	if pending, err := client.GetChainPublish(t.Context()); err != nil || pending.StaleChainLength != length {
		t.Fatalf("StaleChainLength = %d, %v, want %d", pending.StaleChainLength, err, length)
	}
	if err := client.AdoptChain(t.Context(), fake.Public().Chain); err != nil {
		t.Fatal(err)
	}
	if got := fake.GetStaleChainLength(); got != 0 {
		t.Errorf("after an adopt the stale length = %d, want 0", got)
	}
}
