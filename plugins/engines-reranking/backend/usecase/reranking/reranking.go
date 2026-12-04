// Package reranking serves llm.rerank, llm.models and connections.detected of the local-reranker
// connection type: it resolves the profile a row names, keeps one model loaded and maps what fails to
// connection failures.
package reranking

import (
	"context"
	"errors"
	"fmt"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm"
	"github.com/jiva-studio/numen/plugins/engines-reranking/backend/domain/modelslot"
	"github.com/jiva-studio/numen/plugins/engines-reranking/backend/domain/profile"
	"github.com/jiva-studio/numen/plugins/engines-reranking/backend/ports"
)

// detectedName is the name of the one connection the plugin detects.
const detectedName = "Local reranker"

// Reranker scores documents against a query with the model of the profile a row names.
type Reranker struct {
	queue  host.InferenceQueue
	source ports.ProfileSource
	report func(what string, err error)
	open   ports.OpenScorer
	models *modelslot.Slot[ports.Scorer]
}

// New returns a Reranking that reads profiles from source, opens models with open and reports what fails to
// report. The error is the one of the shipped profiles.
func New(source ports.ProfileSource, open ports.OpenScorer, queue host.InferenceQueue, report func(what string, err error)) (*Reranker, error) {
	if _, err := source.Load(func(string, error) {}); err != nil {
		return nil, err
	}
	return &Reranker{source: source, report: report, queue: queue, open: open, models: modelslot.New[ports.Scorer](report)}, nil
}

// Rerank scores each document against the query with the model the row names. No document is no load.
func (r *Reranker) Rerank(ctx context.Context, call connection.Call, query string, documents []string) (scores []float32, err error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(documents) == 0 {
		return nil, nil
	}
	p, err := r.getProfile(call.Options[llm.OptionModel])
	if err != nil {
		return nil, err
	}
	scorer, release, err := r.acquireModel(ctx, p)
	if err != nil {
		return nil, err
	}
	defer release()
	turn, err := r.queue.Acquire(ctx, host.Work{IsUserStarted: call.Priority == connection.PriorityInteractive})
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, turn.Release()) }()
	scores, err = scorer.ScorePairs(ctx, query, documents)
	if err == nil && len(scores) != len(documents) {
		err = fmt.Errorf("the model answered %d scores for %d documents", len(scores), len(documents))
	}
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		r.report(p.ID, err)
		return nil, connection.NewTryNextError(connection.ReasonUnavailable, 0)
	}
	return scores, nil
}

// acquireModel returns the loaded model of the profile and the function that ends its use. The call that
// starts a load reports its failure.
func (r *Reranker) acquireModel(ctx context.Context, p profile.Profile) (ports.Scorer, func(), error) {
	scorer, release, err := r.models.Acquire(ctx, getKey(p), func(loadCtx context.Context) (ports.Scorer, error) {
		scorer, err := r.open(loadCtx, p)
		if err != nil {
			r.report(p.ID, err)
		}
		return scorer, err
	})
	if errors.Is(err, modelslot.ErrClosed) || errors.Is(err, modelslot.ErrNotLoaded) {
		return nil, nil, connection.NewTryNextError(connection.ReasonUnavailable, 0)
	}
	return scorer, release, err
}

func (r *Reranker) getProfile(model string) (profile.Profile, error) {
	table, err := r.loadProfiles()
	if err != nil {
		return profile.Profile{}, err
	}
	p, err := table.GetLocal(model)
	if errors.Is(err, profile.ErrNoProfile) {
		r.report(model, err)
		return profile.Profile{}, connection.NewStopError(connection.ReasonInvalidRequest)
	}
	return p, err
}

func (r *Reranker) loadProfiles() (*profile.Profiles, error) {
	table, err := r.source.Load(r.report)
	if err != nil {
		r.report("profiles", err)
		return nil, connection.NewTryNextError(connection.ReasonUnavailable, 0)
	}
	return table, nil
}

// ListModels lists the profiles that have a tier, as the options of the row field model.
func (r *Reranker) ListModels(ctx context.Context, _ connection.Call, _ connection.OptionsQuery) (connection.ListedOptions, error) {
	if err := ctx.Err(); err != nil {
		return connection.ListedOptions{}, err
	}
	table, err := r.loadProfiles()
	if err != nil {
		return connection.ListedOptions{}, err
	}
	curated := table.GetCurated()
	options := make([]connection.Option, len(curated))
	for i, p := range curated {
		options[i] = connection.Option{Value: p.ID, Title: p.GetOptionTitle(), Group: ""}
	}
	return connection.ListedOptions{Options: options, IsPartial: false}, nil
}

// DetectConnections answers connections.detected with one connection of the type, whether or not a model is
// on this machine.
func (r *Reranker) DetectConnections(ctx context.Context, _ connection.Call) ([]connection.DetectedConnection, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return []connection.DetectedConnection{{Name: detectedName, Fields: map[string]string{}, Path: ""}}, nil
}

// Close stops a load in progress and closes the loaded model.
func (r *Reranker) Close() error {
	return r.models.Close()
}
