package service

import (
	"context"
	"errors"
	"log/slog"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/tools-search-relevance/backend/api"
	"github.com/jiva-studio/numen/plugins/tools-search-relevance/backend/domain/calibration"
	"github.com/jiva-studio/numen/plugins/tools-search-relevance/backend/usecase/calibrate"
	"github.com/jiva-studio/numen/plugins/tools-search-relevance/backend/usecase/relevance"
)

// errNotMounted is a call that reached the service before it was mounted.
var errNotMounted = server.NewAPIError(server.CodeUnavailable, "error.notReady")

func convertError(ctx context.Context, err error) error {
	if ctx.Err() == nil {
		slog.WarnContext(ctx, "a method of search relevance failed", "error", err)
	}
	switch {
	case errors.Is(err, relevance.ErrNotStarted):
		return errNotMounted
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

func convertState(state relevance.State) api.GetFloorResponse {
	out := api.GetFloorResponse{
		Floor:          state.Floor,
		Source:         convertSource(state.Source),
		Model:          state.Model,
		AutomaticFloor: state.AutomaticFloor,
		IsManual:       state.IsManual,
		ManualFloor:    state.ManualFloor,
		Calibration:    nil,
	}
	if c := state.Calibration; c != nil {
		out.Calibration = &api.Calibration{
			Median:       c.Median,
			Spread:       c.Spread,
			Histogram:    c.Histogram,
			QueryCount:   c.QueryCount,
			ChunkCount:   c.ChunkCount,
			CalibratedAt: c.CalibratedTime.Unix(),
		}
	}
	return out
}

func convertCalibrate(outcome calibration.Outcome, state relevance.State) api.CalibrateFloorResponse {
	return api.CalibrateFloorResponse{
		Outcome: convertOutcome(outcome),
		State:   convertState(state),
	}
}

func convertProbe(result relevance.ProbeResult) api.ProbeFloorResponse {
	return api.ProbeFloorResponse{
		BestSimilarity: result.BestSimilarity,
		Floor:          result.Floor,
		DoesPass:       result.DoesPass,
	}
}

func convertSource(source relevance.Source) api.Source {
	switch source {
	case relevance.SourceManual:
		return api.SourceManual
	case relevance.SourceCalibrated:
		return api.SourceCalibrated
	case relevance.SourceModel:
		return api.SourceModel
	case relevance.SourceDefault:
		return api.SourceDefault
	}
	return api.SourceDefault
}

func convertOutcome(outcome calibration.Outcome) api.Outcome {
	switch outcome {
	case calibration.Calibrated:
		return api.OutcomeCalibrated
	case calibration.TooFew:
		return api.OutcomeTooFew
	}
	return api.OutcomeTooFew
}
