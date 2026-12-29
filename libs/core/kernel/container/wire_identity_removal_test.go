package container

import (
	"crypto/rand"
	"testing"
	"time"

	windowidentity "github.com/jiva-studio/numen/libs/core/kernel/adapter/window/identity"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/vaultwiring"
	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/devicelink"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/identity"
	identitylib "github.com/jiva-studio/numen/libs/shared/identity"
)

const accountPluginID = "md.numen.account"

// removalCore is the core of a laptop, as its window and the plugin that carries the chain to the server reach it.
type removalCore struct {
	res    *Resources
	window *windowidentity.UseCases
	plugin *devicelink.AccountLink
}

func openRemovalCore(keys memoryKeys, chains *memoryChain) removalCore {
	clock := testsupport.NewClockAt(time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC))
	res := NewResources()
	SetKeys(res, keys)
	res.Stores.Chains, res.now = chains, clock
	management, supervision := newPluginRoles(GetClock(res), "md.numen.test", "")
	openPluginAccount(res, management, supervision)
	install := pluginInstall{Keys: identity.SharedKeys{Store: res.Stores.Keys, CreateLock: res.Stores.CreateGate}}
	return removalCore{res: res, window: openIdentityUseCases(install, vaultwiring.Parts{Clock: clock}, res, nil), plugin: supervision.accountLink}
}

func (c removalCore) createWithPhone(t *testing.T) string {
	t.Helper()
	words, err := c.window.Identity.GenerateWords.Execute(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.window.Identity.Create.Execute(t.Context(), words); err != nil {
		t.Fatal(err)
	}
	parsed, err := identitylib.ParseRecoveryWords(words)
	if err != nil {
		t.Fatal(err)
	}
	recovery, err := parsed.DeriveRecoveryKey()
	if err != nil {
		t.Fatal(err)
	}
	phone, err := identitylib.NewDeviceKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	stored, err := c.res.Stores.Chains.Read(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	chain, err := identitylib.ParseChain(stored)
	if err != nil {
		t.Fatal(err)
	}
	withPhone, err := chain.AppendDevice(recovery, phone.Public(), "Phone", GetClock(c.res).Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := c.plugin.AdoptChain(t.Context(), withPhone.Bytes()); err != nil {
		t.Fatal(err)
	}
	return phone.Public().Fingerprint().String()
}

func TestADeviceRemovedWhileTheServerIsAwayIsRevokedAfterTheCoreIsBuiltAgain(t *testing.T) {
	t.Parallel()
	keys, chains := memoryKeys{}, &memoryChain{}
	before := openRemovalCore(keys, chains)
	phone := before.createWithPhone(t)
	if err := before.window.Account.Revoke.Execute(t.Context(), phone); err != nil {
		t.Fatal(err)
	}

	after := openRemovalCore(keys, chains)

	if !after.res.links.HasPendingWork(t.Context()) {
		t.Fatal("no work waits for the plugin that publishes the removal")
	}
	devices, err := after.window.Account.List.Execute(t.Context())
	if err != nil || len(devices) != 2 || devices[1].Removal != identitydomain.RemovalPending {
		t.Fatalf("devices = %+v, %v, want the removal of the phone pending", devices, err)
	}
	offered, err := after.plugin.GetChainPublish(t.Context(), accountPluginID)
	if err != nil || !offered.IsReady {
		t.Fatalf("GetChainPublish() = %+v, %v, want the revoke ready", offered, err)
	}
	if err := after.plugin.PutChainPublished(t.Context(), accountPluginID, true, nil); err != nil {
		t.Fatal(err)
	}
	devices, err = after.window.Account.List.Execute(t.Context())
	if err != nil || len(devices) != 1 || !devices[0].IsThis {
		t.Errorf("devices = %+v, %v, want the laptop alone", devices, err)
	}
}

func TestDeletingTheIdentityOfTheWindowClearsTheRemovalsThatWait(t *testing.T) {
	t.Parallel()
	keys, chains := memoryKeys{}, &memoryChain{}
	core := openRemovalCore(keys, chains)
	if err := core.window.Account.Revoke.Execute(t.Context(), core.createWithPhone(t)); err != nil {
		t.Fatal(err)
	}

	if err := core.window.Identity.Delete.Execute(t.Context()); err != nil {
		t.Fatal(err)
	}

	if core.res.links.HasPendingWork(t.Context()) || openRemovalCore(keys, chains).res.links.HasPendingWork(t.Context()) {
		t.Error("the removal of a device outlives its identity")
	}
}
