package account_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/account"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/account/accounttest"
	"github.com/jiva-studio/numen/libs/shared/identity"
)

func TestGetPublicIdentity_ReportsTheEpochTheChainLengthAndThatTheDeviceIsNotRevoked(t *testing.T) {
	fake := accounttest.NewFake(t, pluginID)

	got, err := newClient(t, fake).GetPublicIdentity(t.Context())

	if err != nil || got.KeyEpoch != 0 || got.ChainLength != 2 || got.IsRevoked {
		t.Errorf("identity = %+v, %v, want epoch 0, 2 entries, not revoked", got, err)
	}
}

func TestGetLinkWork_ReturnsNoWorkWhenNoLinkWasStarted(t *testing.T) {
	fake := accounttest.NewFake(t, pluginID)

	work, err := newClient(t, fake).GetLinkWork(t.Context(), 0, 0)

	if err != nil || work.IsActive || work.WantsChannel || len(work.Outbound) != 0 {
		t.Errorf("work = %+v, %v, want an inactive answer", work, err)
	}
}

func TestGetLinkWork_AsksForAChannelWhenTheHostShowsAQRCode(t *testing.T) {
	fake := accounttest.NewFake(t, pluginID)
	if err := fake.ShowLink(); err != nil {
		t.Fatal(err)
	}
	client := newClient(t, fake)

	work, err := client.GetLinkWork(t.Context(), 0, 0)
	if err != nil || !work.IsActive || !work.WantsChannel {
		t.Fatalf("work = %+v, %v, want an active link that wants a channel", work, err)
	}
	if err := client.SetLinkChannel(t.Context(), []byte("0123456789abcdef")); err != nil {
		t.Fatal(err)
	}
	next, err := client.GetLinkWork(t.Context(), work.Version, 0)
	if err != nil || next.WantsChannel || !bytes.Equal(next.ChannelID, []byte("0123456789abcdef")) {
		t.Errorf("work = %+v, %v, want the channel the courier set", next, err)
	}
}

func TestGetLinkWork_ReturnsAtOnceWhenTheVersionDiffers(t *testing.T) {
	fake := accounttest.NewFake(t, pluginID)
	if err := fake.ShowLink(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	work, err := newClient(t, fake).GetLinkWork(ctx, 12345, 20*time.Second)

	if err != nil || !work.IsActive {
		t.Errorf("work = %+v, %v, want an answer within 5 s", work, err)
	}
}

func TestLinkInbound_RejectsBlobWhenNoLinkIsActive(t *testing.T) {
	fake := accounttest.NewFake(t, pluginID)

	err := newClient(t, fake).PutLinkInbound(t.Context(), []byte("blob"))

	if !errors.Is(err, account.ErrNoLink) {
		t.Errorf("error = %v, want ErrNoLink", err)
	}
}

func TestAdoptChain_RefusesBytesThatAreNotAChain(t *testing.T) {
	fake := accounttest.NewFake(t, pluginID)

	err := newClient(t, fake).AdoptChain(t.Context(), []byte("not a chain"))

	if !errors.Is(err, account.ErrInvalidChain) {
		t.Errorf("error = %v, want ErrInvalidChain", err)
	}
}

func TestGetChainPublish_HasNothingPendingBeforeALinkOrRevoke(t *testing.T) {
	fake := accounttest.NewFake(t, pluginID)

	pending, err := newClient(t, fake).GetChainPublish(t.Context())

	if err != nil || pending.IsPending {
		t.Errorf("pending = %+v, %v, want nothing pending", pending, err)
	}
}

func newRevokingFake(t *testing.T) (*accounttest.Fake, *account.Client, identity.DevicePublicKey) {
	t.Helper()
	fake := accounttest.NewFake(t, pluginID)
	phone, err := identity.NewDeviceKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if err := fake.AddDeviceAt(phone.Public(), "Phone", time.Date(2026, time.December, 1, 12, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	client := newClient(t, fake)
	if err := client.PutChainPublished(t.Context(), true, nil); err != nil {
		t.Fatal(err)
	}
	if err := fake.RevokeDevice(phone.Public().Sign); err != nil {
		t.Fatal(err)
	}
	return fake, client, phone.Public()
}

func TestRevokeBoundaries_ReturnsThePendingRevokeSignedWithTheBoundaries(t *testing.T) {
	_, client, phone := newRevokingFake(t)
	share := account.LogPosition{Log: append([]byte{0x02}, bytes.Repeat([]byte{5}, 16)...), Version: 2, Hash: [32]byte{2}}
	catalog := account.LogPosition{Log: []byte{0x01}, Version: 7, Hash: [32]byte{7}}

	signed, err := client.PutRevokeBoundaries(t.Context(), phone.Sign, []account.LogPosition{share, catalog})

	if err != nil {
		t.Fatalf("PutRevokeBoundaries() = %v", err)
	}
	chain, err := identity.ParseChain(signed)
	if err != nil {
		t.Fatal(err)
	}
	boundaries, revoked := chain.GetRoster().GetBoundaries(phone.Sign)
	if !revoked || len(boundaries) != 2 || boundaries[0].Version != 7 || boundaries[1].Version != 2 || boundaries[1].Hash != share.Hash {
		t.Errorf("boundaries = %+v (revoked %v), want the catalog at 7 and the share at 2", boundaries, revoked)
	}
	pending, err := client.GetChainPublish(t.Context())
	if err != nil || !pending.IsPending || !bytes.Equal(pending.Chain, signed) {
		t.Errorf("pending = %v (error %v), want the chain signed with the boundaries", pending.IsPending, err)
	}
}

func TestRevokeBoundaries_RefusesADeviceWhoseRevokeIsNotPending(t *testing.T) {
	fake, client, _ := newRevokingFake(t)
	catalog := account.LogPosition{Log: []byte{0x01}, Version: 7, Hash: [32]byte{7}}

	_, err := client.PutRevokeBoundaries(t.Context(), fake.Public().DeviceSignKey, []account.LogPosition{catalog})

	if err == nil {
		t.Error("the boundaries of a device with no pending revoke are signed, want a refusal")
	}
}

func TestGetLinkWork_TellsTheCourierThisDeviceJoinedTheAccount(t *testing.T) {
	fake := accounttest.NewFake(t, pluginID)
	if err := fake.ScanLink([]byte("0123456789abcdef"), ""); err != nil {
		t.Fatal(err)
	}
	client := newClient(t, fake)
	asked, err := client.GetLinkWork(t.Context(), 0, 0)
	if err != nil || asked.IsJoined {
		t.Fatalf("work = %+v, %v, want a link this device has not joined yet", asked, err)
	}

	if err := fake.JoinLink(); err != nil {
		t.Fatal(err)
	}

	joined, err := client.GetLinkWork(t.Context(), asked.Version, 0)
	if err != nil || !joined.IsJoined {
		t.Errorf("work = %+v, %v, want the link this device joined", joined, err)
	}
}

func TestGetLinkWork_TellsNoJoinForALinkThatEndedWithoutOne(t *testing.T) {
	fake := accounttest.NewFake(t, pluginID)
	if err := fake.ScanLink([]byte("0123456789abcdef"), ""); err != nil {
		t.Fatal(err)
	}
	if err := fake.CloseLink(); err != nil {
		t.Fatal(err)
	}

	work, err := newClient(t, fake).GetLinkWork(t.Context(), 0, 0)

	if err != nil || !work.IsClosed || work.IsJoined {
		t.Errorf("work = %+v, %v, want a closed link this device did not join", work, err)
	}
}
