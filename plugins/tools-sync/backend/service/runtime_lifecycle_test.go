package service

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/account/accounttest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1/syncv1connect"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/api"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/wire/settingswire"
)

func chooseSync(t *testing.T, server *countingServer) (*computer, *Backend) {
	t.Helper()
	d := newComputer(t)
	_, backend := d.start(t, server)
	logError(t, getError(backend.Subscription.ListPlans(t.Context(), api.ListPlansRequest{})))
	expectSignIn(t, server, 0, "after the plans opened")
	return d, backend
}

func TestRuntime_AsksTheServerNothingWhileThePhoneIsSuspended(t *testing.T) {
	server := newCountingServer(t)
	d, backend := chooseSync(t, server)
	if _, err := backend.Lifecycle.Resume(t.Context(), api.ResumeRequest{}); err != nil {
		t.Fatal(err)
	}

	if _, err := backend.Lifecycle.Suspend(t.Context(), api.SuspendRequest{}); err != nil {
		t.Fatal(err)
	}

	// The loops wait on the clock before they ask the server again; Suspend returns once they stopped.
	if waits := d.clock.countActive(); waits != 0 {
		t.Errorf("%d waits of the sync run after the suspend, want none: the suspended plugin would ask the server again", waits)
	}
}

func TestRuntime_AsksTheServerAgainAfterThePhoneResumes(t *testing.T) {
	server := newCountingServer(t)
	_, backend := chooseSync(t, server)
	if _, err := backend.Lifecycle.Suspend(t.Context(), api.SuspendRequest{}); err != nil {
		t.Fatal(err)
	}
	signIns := server.countPath(syncv1connect.SignInServiceGetChallengeProcedure)

	if _, err := backend.Lifecycle.Resume(t.Context(), api.ResumeRequest{}); err != nil {
		t.Fatal(err)
	}

	expectSignIn(t, server, signIns, "after the phone resumed")
}

// countingHost is an installation with no vault that counts the reads of the vaults by the plugin.
type countingHost struct{ lists atomic.Int64 }

func (h *countingHost) serve(t *testing.T) hostcall.Endpoint {
	t.Helper()
	served := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == numenv1connect.VaultsServiceListVaultsProcedure {
			h.lists.Add(1)
		}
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

	waitUntil(t, "three passes over the vaults", func() bool { return host.lists.Load() >= 3 })
}
