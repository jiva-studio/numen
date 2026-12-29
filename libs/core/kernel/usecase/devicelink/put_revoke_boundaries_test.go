package devicelink_test

import (
	"bytes"
	"errors"
	"testing"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/devicelink"
	identitylib "github.com/jiva-studio/numen/libs/shared/identity"
)

func (d *linkDevice) putBoundaries() *devicelink.PutRevokeBoundaries {
	return devicelink.NewPutRevokeBoundaries(d.getLinkDeps())
}

func getShareBoundary() identitylib.LogPosition {
	return identitylib.LogPosition{Log: append([]byte{0x02}, bytes.Repeat([]byte{7}, 16)...), Version: 4, Hash: [32]byte{4}}
}

func getCatalogBoundary() identitylib.LogPosition {
	return identitylib.LogPosition{Log: []byte{0x01}, Version: 9, Hash: [32]byte{9}}
}

func TestRevokeBoundaries_SignsThePendingRevokeAgainWithTheBoundariesInLogOrder(t *testing.T) {
	t.Parallel()
	l := newLinkPair(t)
	target := l.joiner.readRecord(t).Device.SignerKey()
	if err := l.host.revoke().Execute(t.Context(), l.fingerprintOf(t, l.joiner)); err != nil {
		t.Fatal(err)
	}

	signed, err := l.host.putBoundaries().Execute(t.Context(), syncID, target, []identitylib.LogPosition{getShareBoundary(), getCatalogBoundary()}, false)

	if err != nil {
		t.Fatalf("PutRevokeBoundaries() = %v", err)
	}
	chain, err := identitylib.ParseChain(signed)
	if err != nil {
		t.Fatalf("the chain with the boundaries does not parse: %v", err)
	}
	boundaries, revoked := chain.GetRoster().GetBoundaries(target)
	if !revoked || len(boundaries) != 2 || boundaries[0].Version != 9 || boundaries[1].Version != 4 {
		t.Errorf("boundaries = %+v (revoked %v), want the catalog at 9 and then the share at 4", boundaries, revoked)
	}
	if chain.GetRoster().IsActive(target) || len(chain.GetRoster().ListActive()) != 1 {
		t.Errorf("the chain keeps %d active devices and the phone active = %v, want the laptop alone", len(chain.GetRoster().ListActive()), chain.GetRoster().IsActive(target))
	}
	pending, err := l.host.publish().Execute(t.Context(), publisherID)
	if err != nil || !pending.IsPending || !bytes.Equal(pending.Chain, signed) {
		t.Errorf("the courier is given %d bytes (pending %v, error %v), want the chain with the boundaries", len(pending.Chain), pending.IsPending, err)
	}
}

func TestRevokeBoundaries_StoresTheChainWithTheBoundariesOnceTheServerAcceptsIt(t *testing.T) {
	t.Parallel()
	l := newLinkPair(t)
	target := l.joiner.readRecord(t).Device.SignerKey()
	if err := l.host.revoke().Execute(t.Context(), l.fingerprintOf(t, l.joiner)); err != nil {
		t.Fatal(err)
	}
	if _, err := l.host.putBoundaries().Execute(t.Context(), syncID, target, []identitylib.LogPosition{getCatalogBoundary()}, false); err != nil {
		t.Fatal(err)
	}

	if pending := readPublish(t, l.host, publisherID); !pending.IsReady {
		t.Fatalf("GetChainPublish() = %+v, want the revoke ready", pending)
	}

	if err := l.host.answered().Execute(t.Context(), publisherID, true, nil); err != nil {
		t.Fatal(err)
	}

	boundaries, revoked := l.host.readChain(t).GetRoster().GetBoundaries(target)
	if !revoked || len(boundaries) != 1 || !bytes.Equal(boundaries[0].Log, []byte{0x01}) {
		t.Errorf("boundaries in the chain file = %+v (revoked %v), want the catalog boundary", boundaries, revoked)
	}
}

func TestRevokeBoundaries_RefusesWhenNoRevokeOfTheDeviceIsPending(t *testing.T) {
	t.Parallel()
	l := newLinkPair(t)
	phone := l.joiner.readRecord(t).Device.SignerKey()
	laptop := l.host.readRecord(t).Device.SignerKey()
	boundaries := []identitylib.LogPosition{getCatalogBoundary()}

	if _, err := l.host.putBoundaries().Execute(t.Context(), syncID, phone, boundaries, false); !errors.Is(err, identitydomain.ErrNoPendingRevoke) {
		t.Errorf("no revoke pending: error = %v, want ErrNoPendingRevoke", err)
	}
	if err := l.host.revoke().Execute(t.Context(), l.fingerprintOf(t, l.joiner)); err != nil {
		t.Fatal(err)
	}
	before, err := l.host.publish().Execute(t.Context(), publisherID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.host.putBoundaries().Execute(t.Context(), syncID, laptop, boundaries, false); !errors.Is(err, identitydomain.ErrNoPendingRevoke) {
		t.Errorf("the revoke of another device pending: error = %v, want ErrNoPendingRevoke", err)
	}
	after, err := l.host.publish().Execute(t.Context(), publisherID)
	if err != nil || !bytes.Equal(after.Chain, before.Chain) {
		t.Errorf("a refused call changed the pending chain (error %v)", err)
	}
}

func TestRevokeBoundaries_RefusesABoundaryThatIsNotALog(t *testing.T) {
	t.Parallel()
	l := newLinkPair(t)
	target := l.joiner.readRecord(t).Device.SignerKey()
	if err := l.host.revoke().Execute(t.Context(), l.fingerprintOf(t, l.joiner)); err != nil {
		t.Fatal(err)
	}

	_, err := l.host.putBoundaries().Execute(t.Context(), syncID, target, []identitylib.LogPosition{{Log: nil, Version: 1, Hash: [32]byte{1}}}, false)

	if err == nil {
		t.Error("a boundary without a log id is signed, want it refused")
	}
}
