package devicelink_test

import (
	"bytes"
	"context"
	"errors"
	"testing"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/keyentry"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/devicelink"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/identity"
	identitylib "github.com/jiva-studio/numen/libs/shared/identity"
)

func (d *linkDevice) restart() {
	d.deps = identity.NewDeps(d.keys, d.names, d.clock, testsupport.GetMachineEntropy()).WithChains(d.chains)
	d.links = devicelink.NewLinks()
	d.getLinkDeps()
}

func (d *linkDevice) deleteIdentity(ctx context.Context) error {
	return identity.NewDeleteIdentity(d.deps).WithCleanup(d.links.ClearRemovals).Execute(ctx)
}

func (l linked) addTablet(t *testing.T) identitylib.DeviceKey {
	t.Helper()
	tablet := newDeviceKey(t)
	head, err := l.host.readChain(t).AppendDevice(l.host.readRecord(t).Device, tablet.Public(), "Tablet", getNow())
	if err != nil {
		t.Fatal(err)
	}
	if err := l.host.adopt().Execute(t.Context(), head.Bytes()); err != nil {
		t.Fatal(err)
	}
	l.relay.head = head
	return tablet
}

func (l linked) remove(t *testing.T, device identitylib.DevicePublicKey) {
	t.Helper()
	if err := l.host.revoke().Execute(t.Context(), device.Fingerprint().String()); err != nil {
		t.Fatalf("RevokeDevice() = %v", err)
	}
}

func startTwoRemovals(t *testing.T, answerers ...string) (l linked, phone, tablet identitylib.DevicePublicKey) {
	t.Helper()
	l = newLinkPair(t)
	l.host.answerers = answerers
	phone, tablet = l.joiner.readRecord(t).Device.Public(), l.addTablet(t).Public()
	l.remove(t, phone)
	l.remove(t, tablet)
	return l, phone, tablet
}

func requireOnlyTheLaptop(t *testing.T, l linked) {
	t.Helper()
	devices, err := l.host.devices().Execute(t.Context())
	if err != nil || len(devices) != 1 || !devices[0].IsThis {
		t.Errorf("devices = %+v, %v, want the laptop alone", devices, err)
	}
	if active := l.relay.head.GetRoster().ListActive(); len(active) != 1 {
		t.Errorf("the server lists %d active devices, want the laptop alone", len(active))
	}
	if l.host.links.HasPendingWork(t.Context()) {
		t.Error("a removal still waits")
	}
	if kept, isKept := l.host.keys.snapshot()[keyentry.WaitingRemovals]; isKept {
		t.Errorf("the key store still keeps %q", kept)
	}
}

func TestRevokeDevice_ARemovalAskedForWhileTheServerWasAwayGoesOutAfterARestart(t *testing.T) {
	t.Parallel()
	l := newLinkPair(t)
	phone := l.joiner.readRecord(t).Device.Public()
	l.remove(t, phone)

	l.host.restart()

	if !l.host.links.HasPendingWork(t.Context()) {
		t.Fatal("after the restart no work waits for the plugin that publishes the removal")
	}
	if device := readRemoval(t, l.host, phone.Fingerprint().String()); device.Removal != identitydomain.RemovalPending {
		t.Errorf("after the restart the device = %+v, want its removal pending", device)
	}
	l.relay.settle(t, l.host, l.joiner)
	requireOnlyTheLaptop(t, l)
}

func TestRevokeDevice_TwoRemovalsBeforeTheFirstAnswerBothLeaveTheList(t *testing.T) {
	t.Parallel()
	for name, restart := range map[string]func(*linkDevice){"in one run": func(*linkDevice) {}, "over a restart": (*linkDevice).restart} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l, phone, tablet := startTwoRemovals(t)

			restart(l.host)

			for _, device := range []identitylib.DevicePublicKey{phone, tablet} {
				if shown := readRemoval(t, l.host, device.Fingerprint().String()); shown.Removal != identitydomain.RemovalPending {
					t.Errorf("device = %+v, want its removal pending", shown)
				}
			}
			l.relay.settle(t, l.host, l.joiner)
			requireOnlyTheLaptop(t, l)
		})
	}
}

func TestRevokeDevice_TheKeyStoreKeepsTheKeysOfTheDevicesAndNoChain(t *testing.T) {
	t.Parallel()
	l, phone, tablet := startTwoRemovals(t)
	if err := l.host.progress().Execute(t.Context(), phone.Sign, identitydomain.RevokeSignedOut, ""); err != nil {
		t.Fatal(err)
	}

	want := identitydomain.WaitingRemovals{Device: l.host.readRecord(t).Device.SignerKey(), Removals: []identitydomain.WaitingRemoval{
		{Device: phone.Sign, Progress: identitydomain.RevokeSignedOut}, {Device: tablet.Sign},
	}}
	if kept := l.host.keys.snapshot()[keyentry.WaitingRemovals]; kept != want.Encode() {
		t.Errorf("the key store keeps %q, want %q", kept, want.Encode())
	}
}

func TestRevokeDevice_RefusesARemovalTheKeyStoreDoesNotKeep(t *testing.T) {
	t.Parallel()
	for name, breakKeys := range map[string]func(*fakeKeyStore){
		"it cannot be written": func(s *fakeKeyStore) { s.refused = keyentry.WaitingRemovals },
		"it cannot be read":    func(s *fakeKeyStore) { s.locked = keyentry.WaitingRemovals },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l := newLinkPair(t)
			l.host.restart()
			breakKeys(l.host.keys)

			err := l.host.revoke().Execute(t.Context(), l.fingerprintOf(t, l.joiner))

			if !errors.Is(err, identitydomain.ErrKeyStore) {
				t.Errorf("RevokeDevice() = %v, want ErrKeyStore", err)
			}
			if l.host.links.HasPendingWork(t.Context()) {
				t.Error("the refused removal waits for the server")
			}
		})
	}
}

func TestHasPendingWork_ReadsTheRemovalsOnceTheKeyStoreOpens(t *testing.T) {
	t.Parallel()
	l := newLinkPair(t)
	l.remove(t, l.joiner.readRecord(t).Device.Public())
	l.host.restart()
	l.host.keys.locked = keyentry.WaitingRemovals
	if l.host.links.HasPendingWork(t.Context()) {
		t.Fatal("a removal was read from a locked key store")
	}

	l.host.keys.locked = ""

	if !l.host.links.HasPendingWork(t.Context()) {
		t.Error("the removal is lost once the key store opened")
	}
}

func TestRevokeProgress_WritesARefusedChangeAtTheNextCall(t *testing.T) {
	t.Parallel()
	l, phone := startRevoke(t)
	l.host.keys.refused = keyentry.WaitingRemovals
	if err := l.host.progress().Execute(t.Context(), phone, identitydomain.RevokeHeld, ""); err != nil {
		t.Fatal(err)
	}
	l.host.keys.refused = ""

	l.host.links.HasPendingWork(t.Context())
	l.host.restart()

	if device := readRemoval(t, l.host, l.fingerprintOf(t, l.joiner)); device.Removal != identitydomain.RemovalHeld {
		t.Errorf("after the restart the device = %+v, want its removal held", device)
	}
}

func TestRevokeProgress_AFailedRemovalKeepsItsReasonOverARestartAndCanBeAskedForAgain(t *testing.T) {
	t.Parallel()
	l, phone, tablet := startTwoRemovals(t)
	if err := l.host.progress().Execute(t.Context(), phone.Sign, identitydomain.RevokeFailed, "The account server refused the change"); err != nil {
		t.Fatal(err)
	}

	l.host.restart()

	failed := readRemoval(t, l.host, phone.Fingerprint().String())
	if failed.Removal != identitydomain.RemovalFailed || failed.RemovalDetail != "The account server refused the change" {
		t.Errorf("the phone = %+v, want its removal failed with the reason", failed)
	}
	if waiting := readRemoval(t, l.host, tablet.Fingerprint().String()); waiting.Removal != identitydomain.RemovalPending {
		t.Errorf("the tablet = %+v, want its removal pending", waiting)
	}
	l.remove(t, phone)
	l.relay.settle(t, l.host, l.joiner)
	requireOnlyTheLaptop(t, l)
}

func TestRevokeProgress_AHeldRemovalLetsTheNextOneGoOutAndGoesOutOnceItIsBounded(t *testing.T) {
	t.Parallel()
	l, phone, tablet := startTwoRemovals(t, syncID)
	decline := func(device []byte) {
		t.Helper()
		if _, err := l.host.putBoundaries().Execute(t.Context(), syncID, device, nil, true); err != nil {
			t.Fatal(err)
		}
	}
	decline(phone.Sign)
	if err := l.host.progress().Execute(t.Context(), phone.Sign, identitydomain.RevokeHeld, ""); err != nil {
		t.Fatal(err)
	}

	if next := readPublish(t, l.host, syncID); !bytes.Equal(next.RevokedDevice, tablet.Sign) || !next.IsAnswerDue {
		t.Fatalf("GetChainPublish() = %+v, want the removal of the tablet with an answer due", next)
	}
	decline(tablet.Sign)
	if !l.relay.publish(t, l.host) || l.relay.head.GetRoster().IsActive(tablet.Sign) {
		t.Fatal("the server still lists the tablet as active")
	}

	if next := readPublish(t, l.host, syncID); !bytes.Equal(next.RevokedDevice, phone.Sign) || !next.IsAnswerDue || next.IsReady {
		t.Fatalf("GetChainPublish() = %+v, want the removal of the phone to ask for an answer again", next)
	}
	if _, err := l.host.putBoundaries().Execute(t.Context(), syncID, phone.Sign, []identitylib.LogPosition{getCatalogBoundary()}, false); err != nil {
		t.Fatal(err)
	}
	l.relay.settle(t, l.host, l.joiner)
	requireOnlyTheLaptop(t, l)
}

func TestGetChainPublish_KeepsARemovalThatWasHeldBeforeTheRestartHeldUntilItIsBounded(t *testing.T) {
	t.Parallel()
	l, phone := startRevoke(t, syncID)
	if err := l.host.progress().Execute(t.Context(), phone, identitydomain.RevokeHeld, ""); err != nil {
		t.Fatal(err)
	}

	l.host.restart()

	held := readPublish(t, l.host, publisherID)
	if held.Progress != identitydomain.RevokeHeld || held.IsReady || len(held.Chain) == 0 {
		t.Errorf("GetChainPublish() = %+v, want the signed revoke held", held)
	}
	if _, err := l.host.putBoundaries().Execute(t.Context(), syncID, phone, []identitylib.LogPosition{getCatalogBoundary()}, false); err != nil {
		t.Fatal(err)
	}
	if bounded := readPublish(t, l.host, publisherID); bounded.Progress != identitydomain.RevokeSignedOut || !bounded.IsReady {
		t.Errorf("GetChainPublish() = %+v, want the bounded revoke ready", bounded)
	}
}

func TestGetChainPublish_SignsTheRemovalAgainOverAChainAdoptedMeanwhile(t *testing.T) {
	t.Parallel()
	l, _ := startRevoke(t)
	readPublish(t, l.host, publisherID)
	tablet := l.addTablet(t)

	pending := readPublish(t, l.host, publisherID)

	chain, err := identitylib.ParseChain(pending.Chain)
	if err != nil || !chain.IsExtensionOf(l.relay.head) || !chain.GetRoster().IsActive(tablet.SignerKey()) {
		t.Errorf("the pending chain does not extend the chain with the tablet: %v", err)
	}
}

func TestAdoptChain_AChainThatRevokesTheDeviceEndsItsRemoval(t *testing.T) {
	t.Parallel()
	l, phone := startRevoke(t)
	revoked, err := identitylib.ParseChain(readPublish(t, l.host, syncID).Chain)
	if err != nil {
		t.Fatal(err)
	}
	l.relay.head = revoked

	if err := l.host.adopt().Execute(t.Context(), revoked.Bytes()); err != nil {
		t.Fatal(err)
	}

	if err := l.host.progress().Execute(t.Context(), phone, identitydomain.RevokeSignedOut, ""); !errors.Is(err, identitydomain.ErrNoPendingRevoke) {
		t.Errorf("PutRevokeProgress() = %v, want ErrNoPendingRevoke", err)
	}
	requireOnlyTheLaptop(t, l)
}

func TestChainPublished_AnAnswerIsAboutTheRemovalThePluginWasGiven(t *testing.T) {
	t.Parallel()
	l, _, tablet := startTwoRemovals(t)
	given := readPublish(t, l.host, publisherID)
	if err := l.host.adopt().Execute(t.Context(), given.Chain); err != nil {
		t.Fatal(err)
	}
	if next := readPublish(t, l.host, syncID); !bytes.Equal(next.RevokedDevice, tablet.Sign) {
		t.Fatalf("GetChainPublish() = %+v, want the removal of the tablet", next)
	}

	if err := l.host.answered().Execute(t.Context(), publisherID, true, nil); err != nil {
		t.Fatalf("PutChainPublished() = %v", err)
	}

	if !l.host.readChain(t).GetRoster().IsActive(tablet.Sign) || !l.host.links.HasPendingWork(t.Context()) {
		t.Error("the answer to the removal of the phone ended the removal of the tablet")
	}
}

func TestDeleteIdentity_ClearsTheRemovalsThatWaitAndThatFailed(t *testing.T) {
	t.Parallel()
	for name, restart := range map[string]func(*linkDevice){"in one run": func(*linkDevice) {}, "after a restart": (*linkDevice).restart} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l, phone, _ := startTwoRemovals(t)
			if err := l.host.progress().Execute(t.Context(), phone.Sign, identitydomain.RevokeFailed, "refused"); err != nil {
				t.Fatal(err)
			}
			restart(l.host)

			if err := l.host.deleteIdentity(t.Context()); err != nil {
				t.Fatal(err)
			}
			l.host.createAccount(t)

			if l.host.links.HasPendingWork(t.Context()) || readPublish(t, l.host, publisherID).IsPending {
				t.Error("a removal of the deleted identity waits for the server")
			}
			if kept, isKept := l.host.keys.snapshot()[keyentry.WaitingRemovals]; isKept {
				t.Errorf("the key store still keeps %q", kept)
			}
		})
	}
}

func TestGetChainPublish_DropsTheRemovalsOfAnotherIdentity(t *testing.T) {
	t.Parallel()
	l, _ := startRevoke(t)
	left := l.host.keys.snapshot()[keyentry.WaitingRemovals]
	other := newLinkPair(t)
	if err := other.host.keys.SetKey(t.Context(), keyentry.WaitingRemovals, left); err != nil {
		t.Fatal(err)
	}
	other.host.restart()

	pending := readPublish(t, other.host, publisherID)

	if _, isKept := other.host.keys.snapshot()[keyentry.WaitingRemovals]; pending.IsPending || isKept {
		t.Errorf("GetChainPublish() = %+v with the entry kept = %v, want no removal and no entry", pending, isKept)
	}
}

func TestHasPendingWork_ErasesAnEntryThatDoesNotParse(t *testing.T) {
	t.Parallel()
	l := newLinkPair(t)
	if err := l.host.keys.SetKey(t.Context(), keyentry.WaitingRemovals, "?"); err != nil {
		t.Fatal(err)
	}
	l.host.restart()

	hasWork := l.host.links.HasPendingWork(t.Context())

	if _, isKept := l.host.keys.snapshot()[keyentry.WaitingRemovals]; hasWork || isKept {
		t.Errorf("work waits = %v and the entry is kept = %v, want neither", hasWork, isKept)
	}
}
