// Package providerwire turns the answers of the backend into what the core reads from a provider plugin.
package providerwire

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/fileprovider"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/rpcerror"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/vaultprovider"
	numensync "github.com/jiva-studio/numen/plugins/numen-sync"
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
	text := getEnglishText(failure)
	switch {
	case errors.Is(err, host.ErrChanged):
		return fileprovider.NewDropError(fileprovider.CodeChanged, text)
	case errors.Is(err, host.ErrNotExist), failure.Code == server.CodeNotFound:
		return fileprovider.NewDropError(fileprovider.CodeNotFound, text)
	case failure.Code == server.CodeUnavailable:
		return fileprovider.NewDropError(fileprovider.CodeUnavailable, text)
	case failure.Code == server.CodeFailedPrecondition:
		return fileprovider.NewDropError(fileprovider.CodeFailed, text)
	default:
		return NewError(failure)
	}
}

// NewError returns the failure the core reads for the error of a backend method.
func NewError(err error) error {
	failure, ok := errors.AsType[*server.APIError](err)
	if !ok {
		return err
	}
	return rpcerror.New(getRPCCode(failure.Code), errors.New(getEnglishText(failure)))
}

// getEnglishText returns the English sentence of the failure: a provider answers the core with one text, not with a key.
func getEnglishText(failure *server.APIError) string {
	file, err := numensync.Files.ReadFile("locales/en.json")
	if err != nil {
		return failure.Message
	}
	var texts map[string]string
	if err := json.Unmarshal(file, &texts); err != nil {
		return failure.Message
	}
	text, isKey := texts[failure.Message]
	if !isKey {
		return failure.Message
	}
	pairs := make([]string, 0, 2*len(failure.Params))
	for name, value := range failure.Params {
		pairs = append(pairs, "{"+name+"}", value)
	}
	return strings.NewReplacer(pairs...).Replace(text)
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
		return rpcerror.New(rpcerror.FailedPrecondition, errors.New(getEnglishText(failure)))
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
