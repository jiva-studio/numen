package devicelink_test

import (
	"testing"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
)

func TestGetPublicIdentity_ReportsTheEpochTheChainLengthAndThatItIsNotRevoked(t *testing.T) {
	t.Parallel()
	l := newLinkPair(t)
	public, err := l.host.public().Execute(t.Context())
	if err != nil || public.KeyEpoch != 0 || public.ChainLength != l.host.readChain(t).Len() || public.IsRevoked {
		t.Errorf("public identity = %+v, %v", public, err)
	}
}

func TestStartLink_LetsADeviceJoinWhenItsRecordHasNoChainFile(t *testing.T) {
	t.Parallel()
	device := newLinkDevice("Laptop", newClock())
	device.createAccount(t)
	if err := device.chains.Delete(t.Context()); err != nil {
		t.Fatal(err)
	}
	_, err := device.start().Execute(t.Context(), identitydomain.LinkRoleJoiner, identitydomain.LinkModeShow, "")
	if err != nil {
		t.Errorf("a device without a chain file cannot join: %v", err)
	}
}
