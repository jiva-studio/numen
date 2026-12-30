package service

import (
	"context"
	"crypto/rand"
	"errors"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/account"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/account/accounttest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol/signintest"
	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/internal/adapter/datafile"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/internal/adapter/hostidentity"
	serveradapter "github.com/jiva-studio/numen/plugins/numen-account/backend/internal/adapter/server"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/usecase/accountdata"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/usecase/chaincourier"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/usecase/signin"
)

type movableClock struct{ now time.Time }

func (c *movableClock) Now() time.Time { return c.now }

func (*movableClock) Wait(ctx context.Context, _ time.Duration) error { return ctx.Err() }

// acceptedDeletion is a server that deletes the account of any live session.
type acceptedDeletion struct {
	signIn *signin.SignIn
	remote *signintest.Server
}

func (acceptedDeletion) GetAccountDeleteChallenge(context.Context, []byte) (session.Challenge, error) {
	return session.Challenge{ID: []byte("id"), Message: []byte("delete")}, nil
}

func (d acceptedDeletion) DeleteAccount(ctx context.Context, _, _ []byte) error {
	if _, err := d.signIn.GetToken(ctx); err != nil {
		return err
	}
	d.remote.DeleteAccount()
	return nil
}

func (acceptedDeletion) ExportAccount(context.Context) ([]byte, error) { return nil, nil }

// startedPlugin is the part of one run of the plugin that signs in: it keeps its data in the folder of the device.
type startedPlugin struct {
	choices *datafile.Choices
	remove  *accountdata.DeleteCloudData
	adopt   *chaincourier.Adopt
}

func startPlugin(t *testing.T, host *accounttest.Fake, remote *signintest.Server, clock *movableClock, dir string) startedPlugin {
	t.Helper()
	endpoint, err := hostcall.ReadVars(host.BuildVars("token"))
	if err != nil {
		t.Fatal(err)
	}
	core := account.NewClient(endpoint)
	device := hostidentity.New(core)
	data := datafile.New(func() (string, error) { return dir, nil })
	choices := data.GetChoices(remote.URL)
	server := serveradapter.New(serveradapter.Config{Address: func() string { return remote.URL }, HTTP: http.DefaultClient, Now: clock.Now})
	signIn := signin.New(signin.Deps{Identity: device, Server: server, Clock: clock, Choices: choices})
	deletion := acceptedDeletion{signIn: signIn, remote: remote}
	return startedPlugin{
		choices: choices,
		remove: accountdata.NewDeleteCloudData(accountdata.Deps{
			Core: device, Identity: device, Challenges: deletion, Account: deletion, Deletion: signIn, Choices: choices, Marks: data.GetDeletions(remote.URL),
		}),
		adopt: chaincourier.NewAdopt(chaincourier.Deps{Identity: device, Core: core, Chain: serveradapter.NewAccount(server, signIn)}),
	}
}

func TestADeviceThatDeletedTheCloudDataSignsInAgainOnlyAfterThePersonChoosesTheServer(t *testing.T) {
	host := accounttest.NewFake(t, accountprotocol.AccountPluginID)
	clock := &movableClock{now: time.Date(2026, time.December, 29, 12, 0, 0, 0, time.UTC)}
	remote := signintest.NewServer(t, clock.Now, func(key, message, signature []byte) bool {
		return len(signature) == 64 && identity.VerifyForPlugin(key, accountprotocol.AccountPluginID, message, [64]byte(signature))
	}, "session-1", "session-2")
	dir, owner := t.TempDir(), host.Public().AccountFingerprint
	first := startPlugin(t, host, remote, clock, dir)
	if err := first.choices.Choose(t.Context(), owner); err != nil {
		t.Fatal(err)
	}
	if err := first.remove.Execute(t.Context()); err != nil {
		t.Fatal(err)
	}
	if remote.CountSignIns() != 1 {
		t.Fatalf("%d sign-ins, want the one that sent the deletion", remote.CountSignIns())
	}
	if told := host.ListDeletedAccounts(); !slices.Equal(told, []string{owner}) {
		t.Errorf("the host heard of the deleted accounts %v, want %v", told, owner)
	}

	clock.now = clock.now.Add(2 * signintest.SessionLifetime)
	_, laterErr := first.adopt.Execute(t.Context())
	restarted := startPlugin(t, host, remote, clock, dir)
	_, restartErr := restarted.adopt.Execute(t.Context())

	if !errors.Is(laterErr, session.ErrNotChosen) || !errors.Is(restartErr, session.ErrNotChosen) || remote.CountSignIns() != 1 {
		t.Errorf("hours later %v and after a restart %v with %d sign-ins; want session.ErrNotChosen and no new sign-in", laterErr, restartErr, remote.CountSignIns())
	}
	if err := restarted.choices.Choose(t.Context(), owner); err != nil {
		t.Fatal(err)
	}
	// The stand-in serves the sign-in only, so the read of the chain fails after it.
	if _, err := restarted.adopt.Execute(t.Context()); errors.Is(err, session.ErrNotChosen) || remote.CountSignIns() != 2 || remote.CountReopenings() != 1 {
		t.Errorf("after the choice: %v with %d sign-ins and %d reopenings, want a new sign-in that opens the account again", err, remote.CountSignIns(), remote.CountReopenings())
	}
}

// ownAccount is one account with the words of a person, whose devices are added one by one.
type ownAccount struct {
	root  identity.RecoveryKey
	keys  identity.AccountKeys
	chain identity.Chain
}

func newOwnAccount(t *testing.T) *ownAccount {
	t.Helper()
	words, err := identity.NewRecoveryWords(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	root, err := words.DeriveRecoveryKey()
	if err != nil {
		t.Fatal(err)
	}
	keys, err := identity.NewAccountKeys(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	chain, err := identity.NewChain(root, keys, getMade())
	if err != nil {
		t.Fatal(err)
	}
	return &ownAccount{root: root, keys: keys, chain: chain}
}

func getMade() time.Time { return time.Date(2026, time.December, 29, 9, 0, 0, 0, time.UTC) }

func (a *ownAccount) addDevice(t *testing.T, host *accounttest.Fake, name string) {
	t.Helper()
	device, err := identity.NewDeviceKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if a.chain, err = a.chain.AppendDevice(a.root, device.Public(), name, getMade()); err != nil {
		t.Fatal(err)
	}
	wrapped, err := a.keys.WrapForDevice(device.Public())
	if err != nil {
		t.Fatal(err)
	}
	host.SetIdentity(identity.Record{Device: device, Wrapped: wrapped}, a.chain)
}

// deletedAwayWorld is an account that the laptop deleted while the phone, which used the server before, was closed.
type deletedAwayWorld struct {
	account *ownAccount
	phone   *accounttest.Fake
	remote  *signintest.Server
	clock   *movableClock
	dir     string
}

func newDeletedAwayWorld(t *testing.T) deletedAwayWorld {
	t.Helper()
	clock := &movableClock{now: getMade().Add(time.Hour)}
	remote := signintest.NewServer(t, clock.Now, func(key, message, signature []byte) bool {
		return len(signature) == 64 && identity.VerifyForPlugin(key, accountprotocol.AccountPluginID, message, [64]byte(signature))
	}, "session-1", "session-2", "session-3")
	w := deletedAwayWorld{account: newOwnAccount(t), phone: accounttest.NewFake(t, accountprotocol.AccountPluginID), remote: remote, clock: clock, dir: t.TempDir()}
	laptop := accounttest.NewFake(t, accountprotocol.AccountPluginID)
	w.account.addDevice(t, laptop, "Laptop")
	w.account.addDevice(t, w.phone, "Phone")
	onLaptop, onPhone := startPlugin(t, laptop, remote, clock, t.TempDir()), startPlugin(t, w.phone, remote, clock, w.dir)
	for _, one := range []startedPlugin{onLaptop, onPhone} {
		if err := one.choices.Choose(t.Context(), w.phone.Public().AccountFingerprint); err != nil {
			t.Fatal(err)
		}
		// The stand-in serves the sign-in only, so the read of the chain fails after it.
		if _, err := one.adopt.Execute(t.Context()); err == nil {
			t.Fatal("the chain was adopted from a server that serves none")
		}
	}
	if remote.CountSignIns() != 2 {
		t.Fatalf("%d sign-ins, want one of each device", remote.CountSignIns())
	}
	if err := onLaptop.remove.Execute(t.Context()); err != nil {
		t.Fatal(err)
	}
	clock.now = clock.now.Add(90 * 24 * time.Hour)
	return w
}

func TestADeviceThatWasClosedDuringTheDeletionOpensNoAccountWhenItStartsAgain(t *testing.T) {
	w := newDeletedAwayWorld(t)

	phone := startPlugin(t, w.phone, w.remote, w.clock, w.dir)
	_, first := phone.adopt.Execute(t.Context())
	_, later := phone.adopt.Execute(t.Context())

	if !errors.Is(first, session.ErrAccountDeleted) || !errors.Is(later, session.ErrNotChosen) || w.remote.CountReopenings() != 0 || w.remote.CountSignIns() != 2 {
		t.Errorf("the phone got %v, then %v, with %d reopenings; want the deletion once, then no sign-in", first, later, w.remote.CountReopenings())
	}
	if err := phone.choices.Choose(t.Context(), w.phone.Public().AccountFingerprint); err != nil {
		t.Fatal(err)
	}
	if _, err := phone.adopt.Execute(t.Context()); errors.Is(err, session.ErrAccountDeleted) || w.remote.CountReopenings() != 1 {
		t.Errorf("after the choice: %v with %d reopenings, want the account opened again", err, w.remote.CountReopenings())
	}
}

func TestARestoreFromTheWordsOpensADeletedAccountAgainOnADeviceThatUsedTheServer(t *testing.T) {
	w := newDeletedAwayWorld(t)
	w.account.addDevice(t, w.phone, "Phone after the restore")

	phone := startPlugin(t, w.phone, w.remote, w.clock, w.dir)
	_, first := phone.adopt.Execute(t.Context())
	_, later := phone.adopt.Execute(t.Context())

	if !errors.Is(first, session.ErrAccountDeleted) || errors.Is(later, session.ErrNotChosen) || w.remote.CountReopenings() != 1 {
		t.Errorf("the phone got %v, then %v, with %d reopenings; want the deletion once, then the account opened again", first, later, w.remote.CountReopenings())
	}
}
