package service

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/account/accounttest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol/gen/numen/account/v1/accountv1connect"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/api"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/wire/settingswire"
)

// suspendedPeriod is how long a test watches a suspended runtime: the stream of hints opens again within it.
const suspendedPeriod = 5 * time.Second

func chooseSync(t *testing.T, server *countingServer) (*computer, *Backend) {
	t.Helper()
	d := newComputer(t)
	_, backend := d.start(t, server)
	logError(t, getError(backend.Vaults.ListRemoteVaults(t.Context(), api.ListRemoteVaultsRequest{})))
	expectSignIn(t, server, 0, "after the cloud vaults were listed")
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
	if waits := d.clock.countRunningWaits(); waits != 0 {
		t.Errorf("%d waits of the sync run after the suspend, want none: the suspended plugin would ask the server again", waits)
	}
	// A request the stopped loops sent before Suspend returned can reach the server after it, on a connection opened before.
	suspended := server.markNow(t)
	window := time.After(suspendedPeriod)
	for {
		select {
		case <-server.asked:
			if after := server.getPathsOnConnsAcceptedAfter(suspended); len(after) > 0 {
				t.Fatalf("the suspended plugin sent %d requests to the sync server, want none: %v", len(after), after)
			}
		case <-window:
			return
		}
	}
}

func TestRuntime_AsksTheServerAgainAfterThePhoneResumes(t *testing.T) {
	server := newCountingServer(t)
	_, backend := chooseSync(t, server)
	if _, err := backend.Lifecycle.Suspend(t.Context(), api.SuspendRequest{}); err != nil {
		t.Fatal(err)
	}
	signIns := server.countPath(accountv1connect.SignInServiceGetChallengeProcedure)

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
		if strings.HasSuffix(r.URL.Path, "/ListVaults") {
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
	d := newComputerOf(t, accounttest.NewFake(t, accountprotocol.SignInPluginID), host.serve(t))
	server := newCountingServer(t)
	d.startWith(t, map[string]string{settingswire.SettingServer: server.URL, settingswire.SettingSignInServer: server.URL, settingswire.SettingInterval: "1"})

	waitUntil(t, "three passes over the vaults", func() bool { return host.lists.Load() >= 3 })
}
