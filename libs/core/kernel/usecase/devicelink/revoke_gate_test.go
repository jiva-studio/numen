package devicelink_test

import (
	"bytes"
	"errors"
	"testing"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/devicelink"
	identitylib "github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
)

const shareKeeperID = "md.numen.tools.shares"

func (d *linkDevice) progress() *devicelink.PutRevokeProgress {
	return devicelink.NewPutRevokeProgress(d.getLinkDeps())
}

func (d *linkDevice) stale() *devicelink.PutChainStale {
	return devicelink.NewPutChainStale(d.getLinkDeps())
}

func startRevoke(t *testing.T, answerers ...string) (linked, []byte) {
	t.Helper()
	l := newLinkPair(t)
	l.host.answerers = answerers
	if err := l.host.revoke().Execute(t.Context(), l.fingerprintOf(t, l.joiner)); err != nil {
		t.Fatal(err)
	}
	return l, l.joiner.readRecord(t).Device.SignerKey()
}

func readPublish(t *testing.T, d *linkDevice, pluginID string) identitydomain.ChainPublish {
	t.Helper()
	pending, err := d.publish().Execute(t.Context(), pluginID)
	if err != nil {
		t.Fatalf("GetChainPublish() = %v", err)
	}
	return pending
}

func readRemoval(t *testing.T, d *linkDevice, fingerprint string) identitydomain.Device {
	t.Helper()
	devices, err := d.devices().Execute(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, device := range devices {
		if device.Fingerprint == fingerprint {
			return device
		}
	}
	t.Fatalf("devices = %+v, want the device %s listed", devices, fingerprint)
	return identitydomain.Device{}
}

func TestGetChainPublish_WaitsForEveryPluginThatKeepsLogsBeforeARevokeIsReady(t *testing.T) {
	t.Parallel()
	l, phone := startRevoke(t, syncID)

	held := readPublish(t, l.host, publisherID)
	owed := readPublish(t, l.host, syncID)

	if !held.IsPending || held.IsReady || held.IsAnswerDue || !bytes.Equal(held.RevokedDevice, phone) {
		t.Errorf("the publisher sees %+v, want a pending revoke of the phone that is not ready and owes it no answer", held)
	}
	if !owed.IsAnswerDue || owed.IsReady {
		t.Errorf("Numen Sync sees %+v, want its answer due", owed)
	}
	signed, err := l.host.putBoundaries().Execute(t.Context(), syncID, phone, []identitylib.LogPosition{getCatalogBoundary()}, false)
	if err != nil {
		t.Fatal(err)
	}
	ready := readPublish(t, l.host, publisherID)
	if !ready.IsReady || !ready.IsBounded || !bytes.Equal(ready.Chain, signed) || readPublish(t, l.host, syncID).IsAnswerDue {
		t.Errorf("after the answer the publisher sees %+v, want the ready chain with the boundaries of Numen Sync", ready)
	}
}

func TestGetChainPublish_ReadiesARevokeNoPluginKeepsLogsForWithoutBoundaries(t *testing.T) {
	t.Parallel()
	l, _ := startRevoke(t)

	pending := readPublish(t, l.host, publisherID)

	if !pending.IsPending || !pending.IsReady || pending.IsBounded {
		t.Errorf("GetChainPublish() = %+v, want a ready revoke no plugin bounded", pending)
	}
}

func TestRevokeBoundaries_ADeclineReadiesTheRevokeWithoutBoundaries(t *testing.T) {
	t.Parallel()
	l, phone := startRevoke(t, syncID)

	if _, err := l.host.putBoundaries().Execute(t.Context(), syncID, phone, nil, true); err != nil {
		t.Fatal(err)
	}

	pending := readPublish(t, l.host, publisherID)
	if !pending.IsReady || pending.IsBounded {
		t.Errorf("after a decline GetChainPublish() = %+v, want a ready revoke no plugin bounded", pending)
	}
}

func TestRevokeBoundaries_AsksAPluginThatDeclinedForBoundariesAgain(t *testing.T) {
	t.Parallel()
	l, phone := startRevoke(t, syncID)
	if _, err := l.host.putBoundaries().Execute(t.Context(), syncID, phone, nil, true); err != nil {
		t.Fatal(err)
	}

	if !readPublish(t, l.host, syncID).IsAnswerDue {
		t.Fatal("a plugin that declined is asked no more, want it asked until it sends boundaries")
	}
	if _, err := l.host.putBoundaries().Execute(t.Context(), syncID, phone, []identitylib.LogPosition{getCatalogBoundary()}, false); err != nil {
		t.Fatal(err)
	}
	if pending := readPublish(t, l.host, syncID); pending.IsAnswerDue || !pending.IsBounded {
		t.Errorf("after the boundaries GetChainPublish() = %+v, want a bounded revoke with no answer due", pending)
	}
}

func TestRevokeBoundaries_SignsTheBoundariesOfEveryAnswerIntoTheOneRevoke(t *testing.T) {
	t.Parallel()
	l, phone := startRevoke(t, syncID, shareKeeperID)
	if _, err := l.host.putBoundaries().Execute(t.Context(), syncID, phone, []identitylib.LogPosition{getCatalogBoundary()}, false); err != nil {
		t.Fatal(err)
	}
	if readPublish(t, l.host, publisherID).IsReady {
		t.Fatal("the revoke is ready before the second plugin answered")
	}

	signed, err := l.host.putBoundaries().Execute(t.Context(), shareKeeperID, phone, []identitylib.LogPosition{getShareBoundary()}, false)

	if err != nil {
		t.Fatal(err)
	}
	chain, err := identitylib.ParseChain(signed)
	if err != nil {
		t.Fatal(err)
	}
	boundaries, isRevoked := chain.GetRoster().GetBoundaries(phone)
	if !isRevoked || len(boundaries) != 2 || boundaries[0].Version != 9 || boundaries[1].Version != 4 {
		t.Errorf("boundaries = %+v (revoked %v), want the catalog of Numen Sync at 9 and the share at 4", boundaries, isRevoked)
	}
	if !readPublish(t, l.host, publisherID).IsReady {
		t.Error("the revoke is not ready after both plugins answered")
	}
}

func TestRevokeBoundaries_MergesTwoAnswersOfOneLogToTheLaterEntry(t *testing.T) {
	t.Parallel()
	l, phone := startRevoke(t, syncID, shareKeeperID)
	earlier := getCatalogBoundary()
	later := identitylib.LogPosition{Log: earlier.Log, Version: earlier.Version + 3, Hash: [32]byte{12}}
	if _, err := l.host.putBoundaries().Execute(t.Context(), shareKeeperID, phone, []identitylib.LogPosition{later}, false); err != nil {
		t.Fatal(err)
	}

	signed, err := l.host.putBoundaries().Execute(t.Context(), syncID, phone, []identitylib.LogPosition{earlier}, false)

	if err != nil {
		t.Fatal(err)
	}
	chain, err := identitylib.ParseChain(signed)
	if err != nil {
		t.Fatal(err)
	}
	boundaries, _ := chain.GetRoster().GetBoundaries(phone)
	if len(boundaries) != 1 || boundaries[0].Version != later.Version {
		t.Errorf("boundaries = %+v, want the catalog once at version %d", boundaries, later.Version)
	}
}

func TestRevokeProgress_AStaleBoundaryAsksThePluginsToAnswerAgain(t *testing.T) {
	t.Parallel()
	l, phone := startRevoke(t, syncID)
	if _, err := l.host.putBoundaries().Execute(t.Context(), syncID, phone, []identitylib.LogPosition{getCatalogBoundary()}, false); err != nil {
		t.Fatal(err)
	}

	if err := l.host.progress().Execute(t.Context(), phone, identitydomain.RevokeBoundaryStale, ""); err != nil {
		t.Fatal(err)
	}

	if pending := readPublish(t, l.host, publisherID); pending.IsReady {
		t.Errorf("after a stale boundary the publisher sees %+v, want the revoke held for a new answer", pending)
	}
	if !readPublish(t, l.host, syncID).IsAnswerDue {
		t.Error("after a stale boundary Numen Sync owes no answer, want its answer due again")
	}
}

func TestRevokeProgress_ListsTheRemovalStateOfTheDevice(t *testing.T) {
	t.Parallel()
	l, phone := startRevoke(t)
	fingerprint := l.fingerprintOf(t, l.joiner)

	if err := l.host.progress().Execute(t.Context(), phone, identitydomain.RevokeSignedOut, ""); err != nil {
		t.Fatal(err)
	}
	signedOut := readRemoval(t, l.host, fingerprint)
	if err := l.host.progress().Execute(t.Context(), phone, identitydomain.RevokeHeld, ""); err != nil {
		t.Fatal(err)
	}
	held := readRemoval(t, l.host, fingerprint)

	if signedOut.Removal != identitydomain.RemovalSignedOut || held.Removal != identitydomain.RemovalHeld {
		t.Errorf("removal = %v and then %v, want signed out and then held", signedOut.Removal, held.Removal)
	}
	if pending := readPublish(t, l.host, publisherID); pending.Progress != identitydomain.RevokeHeld {
		t.Errorf("GetChainPublish().Progress = %v, want held", pending.Progress)
	}
}

func TestRevokeBoundaries_AnAnswerWithBoundariesEndsAHeldRevoke(t *testing.T) {
	t.Parallel()
	l, phone := startRevoke(t, syncID)
	if _, err := l.host.putBoundaries().Execute(t.Context(), syncID, phone, nil, true); err != nil {
		t.Fatal(err)
	}
	if err := l.host.progress().Execute(t.Context(), phone, identitydomain.RevokeHeld, ""); err != nil {
		t.Fatal(err)
	}

	if _, err := l.host.putBoundaries().Execute(t.Context(), syncID, phone, []identitylib.LogPosition{getCatalogBoundary()}, false); err != nil {
		t.Fatal(err)
	}

	pending := readPublish(t, l.host, publisherID)
	if pending.Progress == identitydomain.RevokeHeld || !pending.IsBounded || !pending.IsReady {
		t.Errorf("GetChainPublish() = %+v, want a ready bounded revoke that is no longer held", pending)
	}
}

func TestRevokeProgress_AFailureEndsTheRevokeAndListsTheDeviceWithTheReason(t *testing.T) {
	t.Parallel()
	l, phone := startRevoke(t)
	fingerprint := l.fingerprintOf(t, l.joiner)

	if err := l.host.progress().Execute(t.Context(), phone, identitydomain.RevokeFailed, "The account server refused the change"); err != nil {
		t.Fatal(err)
	}

	if pending := readPublish(t, l.host, publisherID); pending.IsPending {
		t.Errorf("GetChainPublish() = %+v, want no revoke pending after the failure", pending)
	}
	device := readRemoval(t, l.host, fingerprint)
	if device.Removal != identitydomain.RemovalFailed || device.RemovalDetail != "The account server refused the change" {
		t.Errorf("device = %+v, want the removal failed with the reason", device)
	}
	if err := l.host.revoke().Execute(t.Context(), fingerprint); err != nil {
		t.Fatal(err)
	}
	if again := readRemoval(t, l.host, fingerprint); again.Removal != identitydomain.RemovalPending || again.RemovalDetail != "" {
		t.Errorf("after Remove again the device = %+v, want a pending removal without the old reason", again)
	}
}

func TestRevokeProgress_FailsWhenNoRevokeOfTheDeviceIsPending(t *testing.T) {
	t.Parallel()
	l := newLinkPair(t)

	err := l.host.progress().Execute(t.Context(), l.joiner.readRecord(t).Device.SignerKey(), identitydomain.RevokeSignedOut, "")

	if !errors.Is(err, identitydomain.ErrNoPendingRevoke) {
		t.Errorf("error = %v, want ErrNoPendingRevoke", err)
	}
}

func TestRevokeProgress_FailsForADeviceThatIsNotTheOneOfThePendingRevoke(t *testing.T) {
	t.Parallel()
	l, _ := startRevoke(t)

	err := l.host.progress().Execute(t.Context(), l.host.readRecord(t).Device.SignerKey(), identitydomain.RevokeFailed, "")

	if !errors.Is(err, identitydomain.ErrNoPendingRevoke) {
		t.Errorf("error = %v, want ErrNoPendingRevoke", err)
	}
	if !readPublish(t, l.host, publisherID).IsPending {
		t.Error("the failure of another device ended the pending revoke")
	}
}

func TestChainStale_ReportsALongerLengthAsWorkUntilAChainIsAdopted(t *testing.T) {
	t.Parallel()
	l := newLinkPair(t)
	length := checkedint.ClampUint32(l.host.readChain(t).Len() + 2)

	if err := l.host.stale().Execute(t.Context(), length); err != nil {
		t.Fatal(err)
	}

	if got := readPublish(t, l.host, publisherID).StaleChainLength; got != length {
		t.Errorf("StaleChainLength = %d, want %d", got, length)
	}
	if !l.host.links.HasPendingWork(t.Context()) {
		t.Error("a longer chain of the server is no work for the plugins, want it to wake them")
	}
	if err := l.host.adopt().Execute(t.Context(), l.host.readChain(t).Bytes()); err != nil {
		t.Fatal(err)
	}
	if got := readPublish(t, l.host, publisherID).StaleChainLength; got != 0 || l.host.links.HasPendingWork(t.Context()) {
		t.Errorf("after an adopt StaleChainLength = %d, want 0 and no work left", got)
	}
}

func TestChainStale_IgnoresALengthNotAboveTheChainOfThisDevice(t *testing.T) {
	t.Parallel()
	l := newLinkPair(t)

	if err := l.host.stale().Execute(t.Context(), checkedint.ClampUint32(l.host.readChain(t).Len())); err != nil {
		t.Fatal(err)
	}

	if got := readPublish(t, l.host, publisherID).StaleChainLength; got != 0 {
		t.Errorf("StaleChainLength = %d, want 0 for the length of the chain this device holds", got)
	}
}
