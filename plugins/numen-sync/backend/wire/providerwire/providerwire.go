// Package providerwire turns the answers of the backend into what the core reads from a provider plugin.
package providerwire

import (
	"context"
	"errors"
	"math"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/fileprovider"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/rpcerror"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/vaultprovider"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/api"
	sessiondomain "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
)

// NewDropError returns the file-provider failure for a DropDownload error, described by describe.
func NewDropError(
	ctx context.Context, err error, describe func(context.Context, string, error) *server.APIError,
) error {
	if err == nil {
		return nil
	}
	failure := describe(ctx, api.MethodDropDownload, err)
	switch {
	case errors.Is(err, host.ErrChanged):
		return fileprovider.NewDropError(fileprovider.CodeChanged, failure.Message, failure.Params)
	case errors.Is(err, host.ErrNotExist), failure.Code == server.CodeNotFound:
		return fileprovider.NewDropError(fileprovider.CodeNotFound, failure.Message, failure.Params)
	case failure.Code == server.CodeUnavailable:
		return fileprovider.NewDropError(fileprovider.CodeUnavailable, failure.Message, failure.Params)
	case failure.Code == server.CodeFailedPrecondition:
		return fileprovider.NewDropError(fileprovider.CodeFailed, failure.Message, failure.Params)
	default:
		return NewActionError(failure)
	}
}

// NewActionError returns the failure the core reads for a refused download, connection or disconnection: unavailable for a
// cloud out of reach, else a failed precondition, the codes whose key and params the core passes to the window.
func NewActionError(err error) error {
	failure, ok := errors.AsType[*server.APIError](err)
	if !ok {
		return err
	}
	if failure.Code == server.CodeUnavailable {
		return newKeyError(rpcerror.Unavailable, failure)
	}
	return newKeyError(rpcerror.FailedPrecondition, failure)
}

// NewError returns the failure the core reads for the error of a backend method, with the key and the params of its
// sentence.
func NewError(err error) error {
	failure, ok := errors.AsType[*server.APIError](err)
	if !ok {
		return err
	}
	return newKeyError(getRPCCode(failure.Code), failure)
}

func newKeyError(code rpcerror.Code, failure *server.APIError) error {
	return rpcerror.NewKeyError(code, failure.Message, failure.Params)
}

func getRPCCode(code server.ErrorCode) rpcerror.Code {
	if code == server.CodeFailedPrecondition {
		return rpcerror.FailedPrecondition
	}
	if code == server.CodeUnavailable {
		return rpcerror.Unavailable
	}
	return rpcerror.Internal
}

// IgnoreNotSetUp returns err, or none when it is a device that has no identity or did not choose Numen Sync.
func IgnoreNotSetUp(err error) error {
	if errors.Is(err, sessiondomain.ErrNoIdentity) || errors.Is(err, sessiondomain.ErrSyncNotChosen) {
		return nil
	}
	return err
}

// IsOffline reports whether the failure of a backend method is a cloud out of reach: no server, an unreachable or a busy server.
func IsOffline(err error) bool {
	failure, ok := errors.AsType[*server.APIError](err)
	return ok && failure.Code == server.CodeUnavailable
}

// GetListFailure returns the failure the core reads as the reason the cloud vaults are not listed: none for a cloud out
// of reach, else a failed precondition with the key and the params of err.
func GetListFailure(err error) error {
	if IsOffline(err) {
		return nil
	}
	if failure, ok := errors.AsType[*server.APIError](err); ok {
		return newKeyError(rpcerror.FailedPrecondition, failure)
	}
	return rpcerror.New(rpcerror.FailedPrecondition, err)
}

// JoinRemoteVaults lists the cloud vaults, each with the local vault that is connected to it.
func JoinRemoteVaults(remote []api.RemoteVault, local []api.Vault) []vaultprovider.RemoteVault {
	connected := make(map[string]domain.VaultID, len(local))
	for _, vault := range local {
		if vault.RemoteID != "" {
			connected[vault.RemoteID] = domain.VaultID(vault.ID)
		}
	}
	listed := make([]vaultprovider.RemoteVault, len(remote))
	for i, one := range remote {
		listed[i] = vaultprovider.RemoteVault{
			RemoteID:  one.RemoteID,
			Name:      one.Name,
			SizeBytes: int64(min(one.SizeBytes, math.MaxInt64)),
			VaultID:   connected[one.RemoteID],
		}
	}
	return listed
}
