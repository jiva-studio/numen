package session_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/account"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/account/accounttest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health/healthtest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1/accountv1connect"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/assembly/groups"
	accountadapter "github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/account"
	serveradapter "github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/server"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/synctest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/session/contact"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/session/signin"
)

func newTokenKeep(t *testing.T, hasIdentity bool) (*signin.SignIn, *synctest.Server, *manualClock) {
	t.Helper()
	clock := newManualClock(synctest.GetNow())
	server := synctest.NewServer(t, synctest.NewClock(synctest.GetNow()))
	identity := accounttest.NewFake(t, accountprotocol.SignInPluginID)
	if !hasIdentity {
		identity.RemoveIdentity()
	}
	healthHost := healthtest.NewHost(t)
	identityEndpoint, err := hostcall.ReadVars(identity.BuildVars("token"))
	if err != nil {
		t.Fatal(err)
	}
	healthEndpoint, err := hostcall.ReadVars(healthHost.BuildVars("token"))
	if err != nil {
		t.Fatal(err)
	}
	signIns := groups.Session{
		Identity: accountadapter.New(account.NewClient(identityEndpoint)),
		Server:   serveradapter.New(serveradapter.Config{Address: server.AccountURL, HTTP: server.NewHTTP(), Now: clock.Now}),
		Health:   health.NewClient(healthEndpoint),
		Clock:    clock,
		Jitter:   synctest.NewJitter(1),
		Report:   func(context.Context, error) {},
	}
	keep, signIn, _ := signIns.NewChoosingKeep(contact.New(), chosenSync{})
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- keep.Execute(ctx) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Errorf("Keep ended with %v, want the error of its context", err)
		}
	})
	return signIn, server, clock
}

func TestKeep_GetsTheTokenOfTheSessionItOpened(t *testing.T) {
	signIn, server, _ := newTokenKeep(t, true)

	eventually(t, "the token", func() bool { return signIn.GetToken() != "" })

	if _, isLive := server.ReadSession(t, signIn.GetToken()); !isLive {
		t.Error("GetToken is not the token of a session the server holds")
	}
}

func TestKeep_GetsNoTokenBeforeItSignedIn(t *testing.T) {
	signIn, server, clock := newTokenKeep(t, false)

	clock.awaitWait(t)

	if got := signIn.GetToken(); got != "" {
		t.Errorf("GetToken = %q, want none without an identity", got)
	}
	if opened := server.CountCalls(accountv1connect.SignInServiceSignInProcedure); opened != 0 {
		t.Errorf("sign-ins = %d, want none", opened)
	}
}
