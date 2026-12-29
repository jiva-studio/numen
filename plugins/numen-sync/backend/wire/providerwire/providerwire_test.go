package providerwire

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/fileprovider"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/vaultprovider"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/api"
	sessiondomain "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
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
	describe := func(context.Context, string, error) *server.APIError {
		return server.NewAPIError(server.CodeInternal, "The drop failed.")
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
		describe := func(context.Context, string, error) *server.APIError {
			return server.NewAPIError(tc.code, "The drop failed.")
		}

		err := NewDropError(t.Context(), errors.New("drop"), describe)

		drop, isDrop := errors.AsType[*fileprovider.DropError](err)
		if isFailed := isDrop && drop.Code == fileprovider.CodeFailed; isFailed != tc.isFailed {
			t.Errorf("NewDropError(%s) = %v, code failed = %v, want %v", tc.code, err, isFailed, tc.isFailed)
		}
	}
}

func TestNewError_ReturnsTheCodeOfTheBackendFailure(t *testing.T) {
	t.Parallel()
	for code, want := range map[server.ErrorCode]string{
		server.CodeFailedPrecondition: "failed_precondition: The sync server refused the call.",
		server.CodeUnavailable:        "unavailable: The sync server refused the call.",
		server.CodeNotFound:           "internal: The sync server refused the call.",
	} {
		if err := NewError(server.NewAPIError(code, "The sync server refused the call.")); err == nil || err.Error() != want {
			t.Errorf("NewError(%s) = %v, want %q", code, err, want)
		}
	}
}

func TestNewDropError_ReturnsTheKeyWithItsParams(t *testing.T) {
	t.Parallel()
	failure := &server.APIError{
		Code: server.CodeFailedPrecondition, Message: "error.folderMissing", Params: map[string]string{"name": "Recipes", "path": "/notes/Recipes"},
	}

	err := NewDropError(t.Context(), errors.New("drop"), func(context.Context, string, error) *server.APIError { return failure })

	drop, isDrop := errors.AsType[*fileprovider.DropError](err)
	if !isDrop || drop.Detail != failure.Message || !maps.Equal(drop.Params, failure.Params) {
		t.Errorf("NewDropError = %v, want the key and the params of the failure", err)
	}
}

func TestNewActionError_ReturnsACodeTheCorePassesWithTheKey(t *testing.T) {
	t.Parallel()
	for code, want := range map[server.ErrorCode]string{
		server.CodeUnavailable:        "unavailable: error.sample",
		server.CodeFailedPrecondition: "failed_precondition: error.sample",
		server.CodeInternal:           "failed_precondition: error.sample",
		server.CodeNotFound:           "failed_precondition: error.sample",
	} {
		if err := NewActionError(server.NewAPIError(code, "error.sample")); err == nil || err.Error() != want {
			t.Errorf("NewActionError(%s) = %v, want %q", code, err, want)
		}
	}
	if err := NewActionError(nil); err != nil {
		t.Errorf("NewActionError(nil) = %v, want none", err)
	}
}

func TestNewError_ReturnsAnErrorOfNoBackendFailureAsItIs(t *testing.T) {
	t.Parallel()
	failed := errors.New("the vault is locked")

	if err := NewError(failed); !errors.Is(err, failed) {
		t.Errorf("NewError = %v, want %v", err, failed)
	}
}

func TestNewDropError_ReturnsTheFailureOfAnUnknownCodeWithItsText(t *testing.T) {
	t.Parallel()
	describe := func(context.Context, string, error) *server.APIError {
		return server.NewAPIError(server.CodeInternal, "The drop failed.")
	}

	err := NewDropError(t.Context(), errors.New("drop"), describe)

	if err == nil || err.Error() != "failed_precondition: The drop failed." {
		t.Errorf("NewDropError = %v, want a failed precondition with the text", err)
	}
}

func TestIsOffline_ReturnsFalseForAnErrorOfNoBackendFailure(t *testing.T) {
	t.Parallel()
	if IsOffline(errors.New("the vault is locked")) {
		t.Error("an error of no backend failure is offline")
	}
}
