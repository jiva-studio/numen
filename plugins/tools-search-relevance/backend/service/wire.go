package service

import (
	"github.com/jiva-studio/numen/plugins/tools-search-relevance/backend/api"
	"github.com/jiva-studio/numen/plugins/tools-search-relevance/backend/domain/calibration"
	"github.com/jiva-studio/numen/plugins/tools-search-relevance/backend/usecase/relevance"
)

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
