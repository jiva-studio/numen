// Package usagewire answers the method of the plugin that reads the used part of the monthly allowance.
package usagewire

import (
	"context"
	"errors"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/api"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/usage"
)

// Usage answers GetUsage.
type Usage struct {
	reader     *usage.Reader
	logFailure func(what string, err error)
}

// New returns the method over the reader. It gives logFailure the error of each read that failed.
func New(reader *usage.Reader, logFailure func(what string, err error)) *Usage {
	return &Usage{reader: reader, logFailure: logFailure}
}

// Mount registers the method and returns the first failure of service, an invalid name included.
func (u *Usage) Mount(service *server.API) error {
	server.Handle(service, api.MethodGetUsage, u.getUsage)
	return service.Err()
}

func (u *Usage) getUsage(ctx context.Context, _ api.GetUsageRequest) (api.GetUsageResponse, error) {
	read, err := u.reader.GetUsage(ctx)
	if errors.Is(err, session.ErrNoIdentity) {
		return api.GetUsageResponse{}, server.NewAPIError(server.CodeFailedPrecondition, "This device has no identity.")
	}
	if err != nil {
		if ctx.Err() == nil {
			u.logFailure("read the usage of the allowance", err)
		}
		return api.GetUsageResponse{}, server.NewAPIError(server.CodeUnavailable, "The used allowance could not be read.")
	}
	return api.GetUsageResponse{Percent: read.Percent, ResetsAt: read.ResetsAt.UTC().Format(time.RFC3339)}, nil
}
