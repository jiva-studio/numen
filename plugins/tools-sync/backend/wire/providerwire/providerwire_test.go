package providerwire

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/fileprovider"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/vaultprovider"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/api"
	sessiondomain "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
)

func TestJoinRemoteVaults_NamesTheLocalVaultOfAConnectedRemoteVault(t *testing.T) {
	t.Parallel()
	remote := []api.RemoteVault{
		{RemoteID: "aa", Name: "Work", IsConnected: true, SizeBytes: 1024},
		{RemoteID: "bb", Name: "Notes", IsConnected: false, SizeBytes: 7},
	}
	local := []api.Vault{
		{ID: "v-1", RemoteID: ""},
		{ID: "v-2", RemoteID: "aa"},
	}

	got := JoinRemoteVaults(remote, local)

	want := []vaultprovider.RemoteVault{
		{RemoteID: "aa", Name: "Work", SizeBytes: 1024, VaultID: "v-2"},
		{RemoteID: "bb", Name: "Notes", SizeBytes: 7, VaultID: ""},
	}
	if !slices.Equal(got, want) {
		t.Errorf("JoinRemoteVaults = %v, want %v", got, want)
	}
}

func TestIgnoreNotSetUp_DropsNoIdentityAndSyncNotChosenOnly(t *testing.T) {
	t.Parallel()
	for _, err := range []error{sessiondomain.ErrNoIdentity, fmt.Errorf("list: %w", sessiondomain.ErrSyncNotChosen)} {
		if got := IgnoreNotSetUp(err); got != nil {
			t.Errorf("IgnoreNotSetUp(%v) = %v, want none", err, got)
		}
	}
	for _, err := range []error{sessiondomain.ErrUnauthenticated, sessiondomain.ErrUnreachable} {
		if got := IgnoreNotSetUp(err); !errors.Is(got, err) {
			t.Errorf("IgnoreNotSetUp(%v) = %v, want the error", err, got)
		}
	}
}

func TestIsOffline_MatchesAnUnavailableFailureOnly(t *testing.T) {
	t.Parallel()
	if !IsOffline(server.NewAPIError(server.CodeUnavailable, "The sync server cannot be reached.")) {
		t.Error("an unavailable failure is not offline")
	}
	if IsOffline(server.NewAPIError(server.CodeFailedPrecondition, "Sign in again.")) {
		t.Error("a refused sign-in is offline")
	}
}

func TestGetListFailure_ReturnsTheTextOfTheFailure(t *testing.T) {
	t.Parallel()
	err := GetListFailure(server.NewAPIError(server.CodeInternal, "The sync server answered with an error."))

	if err == nil || err.Error() != "failed_precondition: The sync server answered with an error." {
		t.Fatalf("GetListFailure = %v, want a failed precondition with the text of the failure", err)
	}
}

func TestGetListFailure_ReturnsNoneForACloudOutOfReach(t *testing.T) {
	t.Parallel()
	if err := GetListFailure(server.NewAPIError(server.CodeUnavailable, "The sync server cannot be reached.")); err != nil {
		t.Fatalf("GetListFailure = %v, want none", err)
	}
}

func TestNewDropError_ReturnsNoneForADropThatSucceeded(t *testing.T) {
	t.Parallel()
	describe := func(context.Context, string, error) (server.ErrorCode, string) {
		return server.CodeInternal, "The drop failed."
	}

	if err := NewDropError(t.Context(), nil, describe); err != nil {
		t.Errorf("NewDropError(nil) = %v, want none", err)
	}
}

func TestNewDropError_ReturnsTheCodeFailedOnlyForAFailedPrecondition(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		code     server.ErrorCode
		isFailed bool
	}{
		{server.CodeFailedPrecondition, true},
		{server.CodeInternal, false},
	} {
		describe := func(context.Context, string, error) (server.ErrorCode, string) { return tc.code, "The drop failed." }

		err := NewDropError(t.Context(), errors.New("drop"), describe)

		if err == nil {
			t.Fatalf("NewDropError(%s) = nil, want the error of the drop", tc.code)
		}
		drop, isDrop := errors.AsType[*fileprovider.DropError](err)
		if isFailed := isDrop && drop.Code == fileprovider.CodeFailed; isFailed != tc.isFailed {
			t.Errorf("NewDropError(%s) = %v, code failed = %v, want %v", tc.code, err, isFailed, tc.isFailed)
		}
	}
}
