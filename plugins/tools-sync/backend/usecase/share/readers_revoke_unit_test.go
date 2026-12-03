package share

import (
	"crypto/rand"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/identity"
	domainshare "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/trust"
)

// revocableAccount is an account of two devices whose recovery key can revoke the first.
type revocableAccount struct {
	recovery identity.RecoveryKey
	keys     identity.AccountKeys
	chain    identity.Chain
	device   identity.DeviceKey
	at       time.Time
}

func newRevocableAccount(t *testing.T) revocableAccount {
	t.Helper()
	at := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)
	words, err := identity.NewRecoveryWords(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	recovery, err := words.DeriveRecoveryKey()
	if err != nil {
		t.Fatal(err)
	}
	keys, err := identity.NewAccountKeys(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	chain, err := identity.NewChain(recovery, keys, at)
	if err != nil {
		t.Fatal(err)
	}
	account := revocableAccount{recovery: recovery, keys: keys, at: at}
	for i, name := range []string{"Laptop", "Phone"} {
		device, err := identity.NewDeviceKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		if chain, err = chain.AppendDevice(recovery, device.Public(), name, at.Add(time.Duration(i+1)*time.Minute)); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			account.device = device
		}
	}
	account.chain = chain
	return account
}

func (e *shareEnv) useAccount(chain identity.Chain, device []byte) {
	e.acc = testAccount{chain: chain.Bytes(), deviceKey: device}
	e.chain.chain = chain.Bytes()
	e.id.id.Chain, e.id.id.DeviceSignKey = chain.Bytes(), device
	e.shares.logChain = chain.Bytes()
}

func TestReadShares_RefusesACachedShareWhoseAuthorARevokeLaterPinsPastTheCachedHead(t *testing.T) {
	env := newShareEnv(t)
	account := newRevocableAccount(t)
	env.useAccount(account.chain, account.device.Public().Sign)
	l := newOwnerLog(t, env)
	l.add(t, "Anna")
	readShares(t, env)
	entries := l.getEntries()
	head := entries[len(entries)-1]
	boundary := identity.LogPosition{Log: trust.GetShareLogID(l.shareID), Version: head.Version + 1, Hash: [32]byte{1}}
	revoked, _, err := account.chain.RevokeDevice(account.recovery, account.keys, account.device.Public().Sign,
		[]identity.LogPosition{boundary}, rand.Reader, account.at.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	env.useAccount(revoked, account.device.Public().Sign)

	_, err = NewReadShares(env.deps).Execute(t.Context(), unitShareVault)

	if !errors.Is(err, domainshare.ErrDamagedLog) {
		t.Errorf("error = %v, want ErrDamagedLog: the revoke pins the share log of the revoked device past the cached head", err)
	}
}
