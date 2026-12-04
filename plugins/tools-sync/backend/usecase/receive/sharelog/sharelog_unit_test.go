package sharelog

import (
	"crypto/rand"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/receive/receivetest"
)

func TestRefuseShorterChain_DirectCases(t *testing.T) {
	t.Parallel()
	owner := receivetest.NewPerson(t)
	stranger := receivetest.NewPerson(t)

	if err := refuseShorterChain(nil, owner.Chain.Bytes()); err != nil {
		t.Fatalf("empty stored chain: err = %v, want nil", err)
	}
	if err := refuseShorterChain([]byte("bad"), owner.Chain.Bytes()); err == nil {
		t.Fatal("expected parse error for invalid stored chain")
	}
	if err := refuseShorterChain(owner.Chain.Bytes(), []byte("bad")); err == nil {
		t.Fatal("expected parse error for invalid served chain")
	}
	if err := refuseShorterChain(owner.Chain.Bytes(), owner.Chain.Bytes()); err != nil {
		t.Fatalf("equal chains: err = %v, want nil", err)
	}

	extraDevice, err := identity.NewDeviceKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, time.November, 24, 12, 0, 0, 0, time.UTC)
	longer, err := owner.Chain.AppendDevice(owner.Device, extraDevice.Public(), "phone", at)
	if err != nil {
		t.Fatal(err)
	}
	if err := refuseShorterChain(owner.Chain.Bytes(), longer.Bytes()); err != nil {
		t.Fatalf("longer served chain: err = %v, want nil", err)
	}
	if err := refuseShorterChain(longer.Bytes(), owner.Chain.Bytes()); !errors.Is(err, ErrChainRolledBack) {
		t.Fatalf("shorter prefix served chain: err = %v, want %v", err, ErrChainRolledBack)
	}
	if err := refuseShorterChain(longer.Bytes(), stranger.Chain.Bytes()); err != nil {
		t.Fatalf("shorter unrelated chain: err = %v, want nil", err)
	}
}
