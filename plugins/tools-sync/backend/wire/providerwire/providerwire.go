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
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/api"
	sessiondomain "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
)

// NewDropError returns the file-provider failure for a DropDownload error, described by describe.
func NewDropError(
	ctx context.Context, err error, describe func(context.Context, string, error) (server.ErrorCode, string),
) error {
	if err == nil {
		return nil
	}
	code, text := describe(ctx, api.MethodDropDownload, err)
	switch {
	case errors.Is(err, host.ErrChanged):
		return fileprovider.NewDropError(fileprovider.CodeChanged, text)
	case errors.Is(err, host.ErrNotExist), code == server.CodeNotFound:
		return fileprovider.NewDropError(fileprovider.CodeNotFound, text)
	case code == server.CodeUnavailable:
		return fileprovider.NewDropError(fileprovider.CodeUnavailable, text)
	case code == server.CodeFailedPrecondition:
		return fileprovider.NewDropError(fileprovider.CodeFailed, text)
	default:
		return NewError(server.NewAPIError(code, text))
	}
}

// NewError returns the failure the core reads for the error of a backend method.
func NewError(err error) error {
	failure, ok := errors.AsType[*server.APIError](err)
	if !ok {
		return err
	}
	return rpcerror.New(getRPCCode(failure.Code), errors.New(failure.Message))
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
// of reach, else a failed precondition with the text of err.
func GetListFailure(err error) error {
	if IsOffline(err) {
		return nil
	}
	if failure, ok := errors.AsType[*server.APIError](err); ok {
		return rpcerror.New(rpcerror.FailedPrecondition, errors.New(failure.Message))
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
