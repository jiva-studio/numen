// Package errorwire turns the errors of the methods into the codes and the keys of the sentences the
// frontend reads, and writes the full errors to the log.
package errorwire

import (
	"context"
	"errors"
	"log/slog"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/tools-search-relevance/backend/usecase/calibrate"
	"github.com/jiva-studio/numen/plugins/tools-search-relevance/backend/usecase/relevance"
)

// ErrNotMounted is a call that reached the service before it was mounted.
var ErrNotMounted = server.NewAPIError(server.CodeUnavailable, "error.notReady")

// ConvertError returns the failure of a method as the frontend reads it.
func ConvertError(ctx context.Context, err error) error {
	if ctx.Err() == nil {
		slog.WarnContext(ctx, "a method of search relevance failed", "error", err)
	}
	switch {
	case errors.Is(err, relevance.ErrNotStarted):
		return ErrNotMounted
	case errors.Is(err, host.ErrInvalidFloor):
		return server.NewAPIError(server.CodeInvalidArgument, "error.invalidThreshold")
	case errors.Is(err, calibrate.ErrRecipeChanged), errors.Is(err, host.ErrRecipeMismatch):
		return server.NewAPIError(server.CodeFailedPrecondition, "error.modelChanged")
	case errors.Is(err, host.ErrNoVault):
		return server.NewAPIError(server.CodeFailedPrecondition, "error.noVault")
	case errors.Is(err, host.ErrNoSearchSource):
		return server.NewAPIError(server.CodeUnavailable, "error.noSearchModel")
	case errors.Is(err, host.ErrEmbeddingFailed):
		return server.NewAPIError(server.CodeUnavailable, "error.modelFailed")
	case errors.Is(err, context.Canceled):
		return server.NewAPIError(server.CodeUnavailable, "error.internal")
	case errors.Is(err, host.ErrPermissionDenied):
		return server.NewAPIError(server.CodePermissionDenied, "error.internal")
	case errors.Is(err, host.ErrUnknownVault):
		return server.NewAPIError(server.CodeNotFound, "error.internal")
	default:
		return server.NewAPIError(server.CodeInternal, "error.internal")
	}
}
