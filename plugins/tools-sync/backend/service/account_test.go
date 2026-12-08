package service_test

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1/syncv1connect"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/api"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/assembly/groups"
	sessiondomain "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/choicefile"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/service"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/synctest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/accountdata"
)

func newAccountBackend(t *testing.T) (*service.Backend, *world) {
	t.Helper()
	w := newWorld(t)
	signIns := groups.Session{Identity: w.c.Account, Server: w.c.Sessions, Health: w.c.NewHealth(), Clock: w.c.Clock, Jitter: synctest.NewJitter(1), Report: func(context.Context, error) {}}
	_, signIn := signIns.NewKeep()
	deps := accountdata.Deps{Identity: w.c.Account, Challenges: w.c.Sessions, Account: w.c.Cloud, Deletion: signIn}
	return service.NewBackend(w.c.SyncDeps()).WithAccountData(deps), w
}

func TestDeleteCloudData_EndsTheSessionAndKeepsTheNextAccountEmpty(t *testing.T) {
	backend, w := newAccountBackend(t)
	w.c.Connect(t, "Test")
	if entries := w.c.ReadCatalog(t); len(entries) == 0 {
		t.Fatal("the original account has no catalog entries")
	}

	if _, err := backend.Account.DeleteCloudData(t.Context(), api.DeleteCloudDataRequest{}); err != nil {
		t.Fatal(err)
	}

	if w.c.HasSession(t) {
		t.Error("the original session still works after deletion")
	}
	if err := w.c.SignIn(t.Context()); err != nil {
		t.Fatalf("sign in to an empty account: %v", err)
	}
	if entries := w.c.ReadCatalog(t); len(entries) != 0 {
		t.Errorf("the new account has %d catalog entries, want none", len(entries))
	}
}

func TestDeleteCloudData_KeepsTheNotesOfTheVaultsOnThisDevice(t *testing.T) {
	backend, w := newAccountBackend(t)
	w.c.Connect(t, "Test")
	w.c.WriteNote("Test", "a.md", "# Plan")

	if _, err := backend.Account.DeleteCloudData(t.Context(), api.DeleteCloudDataRequest{}); err != nil {
		t.Fatal(err)
	}

	if text, isThere := w.c.ReadNote("Test", "a.md"); !isThere || text != "# Plan" {
		t.Errorf("note = %q, %v, want the text it had before the deletion", text, isThere)
	}
}

func TestDeleteCloudData_UnlinksTheSyncedVaultsOfThisDevice(t *testing.T) {
	w := newWorld(t)
	w.c.Connect(t, "Test")
	w.c.WriteNote("Test", "a.md", "# Plan")
	public, err := w.c.Account.GetPublicIdentity(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	choices := choicefile.New().GetChoices("sync.example.test")
	if err := choices.Choose(t.Context(), public.AccountFingerprint); err != nil {
		t.Fatal(err)
	}
	signIns := groups.Session{
		Identity: w.c.Account, Server: w.c.Sessions, Health: w.c.NewHealth(), Clock: w.c.Clock, Jitter: synctest.NewJitter(1), Report: func(context.Context, error) {},
		Choices: choices, Host: w.c.Host, Links: w.c.State,
	}
	_, signIn := signIns.NewKeep()
	deps := accountdata.Deps{
		Identity: w.c.Account, Challenges: w.c.Sessions, Account: w.c.Cloud, Deletion: signIn, Choice: choices,
		Vaults: w.c.Host, Links: w.c.State,
	}
	backend := service.NewBackend(w.c.SyncDeps()).WithAccountData(deps)
	if _, err := backend.Account.DeleteCloudData(t.Context(), api.DeleteCloudDataRequest{}); err != nil {
		t.Fatal(err)
	}
	before := w.server.CountCalls(syncv1connect.SignInServiceSignInProcedure)

	_, err = signIn.Execute(t.Context())

	if !errors.Is(err, sessiondomain.ErrSyncNotChosen) {
		t.Errorf("sign-in after the deletion = %v, want ErrSyncNotChosen", err)
	}
	if calls := w.server.CountCalls(syncv1connect.SignInServiceSignInProcedure) - before; calls != 0 {
		t.Errorf("the server ran %d sign-ins after the deletion, want none", calls)
	}
	if text, isThere := w.c.ReadNote("Test", "a.md"); !isThere || text != "# Plan" {
		t.Errorf("note = %q, %v, want the text it had before the deletion", text, isThere)
	}
}

func TestDeleteCloudData_AsksNoServerWhenThisDeviceHasNoIdentity(t *testing.T) {
	backend, w := newAccountBackend(t)
	w.c.Fake.RemoveIdentity()

	_, err := backend.Account.DeleteCloudData(t.Context(), api.DeleteCloudDataRequest{})

	if !errors.Is(err, sessiondomain.ErrNoIdentity) {
		t.Errorf("error = %v, want ErrNoIdentity", err)
	}
	if calls := w.server.CountCalls(syncv1connect.AccountServiceDeleteAccountProcedure); calls != 0 {
		t.Errorf("the server ran %d deletions, want none", calls)
	}
}

func TestGetAccountState_ReturnsDeletedOnceThisDeviceDeletedTheCloudData(t *testing.T) {
	backend, _ := newAccountBackend(t)
	before, err := backend.Account.GetAccountState(t.Context(), api.GetAccountStateRequest{})
	if err != nil || !before.HasIdentity || before.IsDeleted || before.Account == "" {
		t.Fatalf("state before = %+v, %v, want an identity whose cloud data is not deleted", before, err)
	}
	if _, err := backend.Account.DeleteCloudData(t.Context(), api.DeleteCloudDataRequest{}); err != nil {
		t.Fatal(err)
	}

	after, err := backend.Account.GetAccountState(t.Context(), api.GetAccountStateRequest{})

	if err != nil || !after.IsDeleted || after.Account != before.Account {
		t.Errorf("state after = %+v, %v, want the cloud data of %s deleted", after, err, before.Account)
	}
}

func TestGetAccountState_ReportsNoIdentityWithoutAnError(t *testing.T) {
	backend, w := newAccountBackend(t)
	w.c.Fake.RemoveIdentity()

	got, err := backend.Account.GetAccountState(t.Context(), api.GetAccountStateRequest{})

	if err != nil || got != (api.GetAccountStateResponse{}) {
		t.Errorf("state = %+v, %v, want an empty answer", got, err)
	}
}

func TestExportAccountData_ReturnsTheDocumentOfTheServer(t *testing.T) {
	backend, w := newAccountBackend(t)
	w.c.Connect(t, "Test")

	answer, err := backend.Account.ExportAccountData(t.Context(), api.ExportAccountDataRequest{})

	if err != nil {
		t.Fatal(err)
	}
	var document struct {
		Account string `json:"account"`
		Vaults  []struct {
			ID string `json:"id"`
		} `json:"vaults"`
	}
	if err := json.Unmarshal([]byte(answer.Document), &document); err != nil {
		t.Fatalf("the document is not JSON: %v", err)
	}
	if document.Account == "" || len(document.Vaults) != 1 {
		t.Errorf("document = %+v, want the account and its one vault", document)
	}
}

func TestExportAccountData_AsksNoServerWhenThisDeviceHasNoIdentity(t *testing.T) {
	backend, w := newAccountBackend(t)
	w.c.Fake.RemoveIdentity()

	_, err := backend.Account.ExportAccountData(t.Context(), api.ExportAccountDataRequest{})

	if !errors.Is(err, sessiondomain.ErrNoIdentity) {
		t.Errorf("error = %v, want ErrNoIdentity", err)
	}
	if calls := w.server.CountCalls(syncv1connect.AccountServiceExportAccountProcedure); calls != 0 {
		t.Errorf("the server ran %d exports, want none", calls)
	}
}

func TestGetSubscription_ReportsNoSubscriptionAfterCloudDataDeletion(t *testing.T) {
	backend, _ := newAccountBackend(t)
	request := api.GetSubscriptionRequest{}
	before, err := backend.Subscription.GetSubscription(t.Context(), request)
	if err != nil || before.Phase != api.PhaseActive || before.Plan == "" {
		t.Fatalf("subscription before deletion = %+v, %v, want an active plan", before, err)
	}
	if _, err := backend.Account.DeleteCloudData(t.Context(), api.DeleteCloudDataRequest{}); err != nil {
		t.Fatal(err)
	}

	after, err := backend.Subscription.GetSubscription(t.Context(), request)

	want := api.GetSubscriptionResponse{HasIdentity: true, IsSyncChosen: true, Phase: api.PhaseNone}
	if err != nil || !reflect.DeepEqual(after, want) {
		t.Errorf("subscription after deletion = %+v, %v, want %+v", after, err, want)
	}
}
