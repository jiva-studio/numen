package service

import (
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1/syncv1connect"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/api"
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
