package service

import (
	"errors"
	"net/http"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
)

const textFileAbsent = "This file is not on this device."

func readVaultError(err error) error {
	switch {
	case errors.Is(err, host.ErrOutside), errors.Is(err, host.ErrNoVault):
		return server.NewAPIError(server.CodePermissionDenied, err.Error())
	case errors.Is(err, host.ErrFileAbsent):
		return server.NewAPIError(server.CodeFailedPrecondition, textFileAbsent)
	}
	return server.NewAPIError(server.CodeNotFound, err.Error())
}

func getStatus(err error) int {
	switch {
	case errors.Is(err, host.ErrOutside), errors.Is(err, host.ErrNoVault):
		return http.StatusForbidden
	case errors.Is(err, host.ErrFileAbsent):
		return http.StatusPreconditionFailed
	}
	return http.StatusNotFound
}
