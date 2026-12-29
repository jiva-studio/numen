package service

import (
	"context"
	"errors"
	"net/http"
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
type acceptedDeletion struct{ signIn *signin.SignIn }

func (acceptedDeletion) GetAccountDeleteChallenge(context.Context, []byte) (session.Challenge, error) {
	return session.Challenge{ID: []byte("id"), Message: []byte("delete")}, nil
}

func (d acceptedDeletion) DeleteAccount(ctx context.Context, _, _ []byte) error {
	_, err := d.signIn.GetToken(ctx)
	return err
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
	deletion := acceptedDeletion{signIn: signIn}
	return startedPlugin{
		choices: choices,
		remove: accountdata.NewDeleteCloudData(accountdata.Deps{
			Identity: device, Challenges: deletion, Account: deletion, Deletion: signIn, Choices: choices, Marks: data.GetDeletions(remote.URL),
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
	if _, err := restarted.adopt.Execute(t.Context()); errors.Is(err, session.ErrNotChosen) || remote.CountSignIns() != 2 {
		t.Errorf("after the choice: %v with %d sign-ins, want a new sign-in", err, remote.CountSignIns())
	}
}
