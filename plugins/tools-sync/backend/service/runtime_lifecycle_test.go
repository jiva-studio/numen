package service

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/account/accounttest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1/syncv1connect"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/api"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/wire/settingswire"
)

// suspendedPeriod is how long a test watches a suspended runtime: the stream of hints opens again within it.
const suspendedPeriod = 5 * time.Second

func chooseSync(t *testing.T, server *countingServer) *Backend {
	t.Helper()
	_, backend := newComputer(t).start(t, server)
	logError(t, getError(backend.Subscription.ListPlans(t.Context(), api.ListPlansRequest{})))
	expectSignIn(t, server, 0, "after the plans opened")
	return backend
}

func TestRuntime_AsksTheServerNothingWhileThePhoneIsSuspended(t *testing.T) {
	server := newCountingServer(t)
	backend := chooseSync(t, server)
	if _, err := backend.Lifecycle.Resume(t.Context(), api.ResumeRequest{}); err != nil {
		t.Fatal(err)
	}

	if _, err := backend.Lifecycle.Suspend(t.Context(), api.SuspendRequest{}); err != nil {
		t.Fatal(err)
	}
	before := server.getPaths()
	time.Sleep(suspendedPeriod)

	if after := server.getPaths(); len(after) != len(before) {
		t.Errorf("the suspended plugin sent %d requests to the sync server, want none: %v", len(after)-len(before), after[len(before):])
	}
}

func TestRuntime_AsksTheServerAgainAfterThePhoneResumes(t *testing.T) {
	server := newCountingServer(t)
	backend := chooseSync(t, server)
	if _, err := backend.Lifecycle.Suspend(t.Context(), api.SuspendRequest{}); err != nil {
		t.Fatal(err)
	}
	signIns := server.countPath(syncv1connect.SignInServiceGetChallengeProcedure)

	if _, err := backend.Lifecycle.Resume(t.Context(), api.ResumeRequest{}); err != nil {
		t.Fatal(err)
	}

	expectSignIn(t, server, signIns, "after the phone resumed")
}

// countingHost is an installation with no vault that counts the calls of the plugin.
type countingHost struct{ calls atomic.Int64 }

func (h *countingHost) serve(t *testing.T) hostcall.Endpoint {
	t.Helper()
	served := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		h.calls.Add(1)
		w.Header().Set("Content-Type", "application/proto")
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(served.Close)
	return hostcall.Endpoint{BaseURL: served.URL, Token: "token"}
}

func TestRuntime_KeepsPassingOverTheVaultsWithoutResumeAsTheDesktopRunsIt(t *testing.T) {
	host := &countingHost{}
	d := newComputerOf(t, accounttest.NewFake(t, syncprotocol.SignInPluginID), host.serve(t))
	d.startWith(t, map[string]string{settingswire.SettingServer: newCountingServer(t).URL, settingswire.SettingInterval: "1"})
	time.Sleep(time.Second)
	before := host.calls.Load()

	time.Sleep(3 * time.Second)

	if after := host.calls.Load(); after <= before {
		t.Errorf("the plugin read the vaults %d times in three intervals with no Resume, want the passes to go on", after-before)
	}
}
