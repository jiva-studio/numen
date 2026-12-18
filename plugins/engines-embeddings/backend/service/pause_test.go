package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm/llmtest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health/healthtest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/searchsource"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/internal/adapter/console"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/internal/adapter/engine"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/internal/adapter/hostmodel"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/internal/adapter/sourcehealth"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/ports"
)

// limitedService describes its model and refuses every text as rate limited, asking for a wait.
type limitedService struct{ wait time.Duration }

func (s limitedService) Embed(context.Context, connection.Call, *llm.EmbedRequest) (*llm.EmbedResult, error) {
	return nil, connection.NewTryNextError(connection.ReasonRateLimited, s.wait)
}

func (s limitedService) GetProfile(context.Context, connection.Call) (*llm.Profile, error) {
	return &llm.Profile{Model: "e5-large", Source: "compute https://compute.example.org", Width: 4, MaxTokens: 512}, nil
}

func newConnectionHandler(t *testing.T, service limitedService) handler {
	t.Helper()
	hostHealth := healthtest.NewHost(t)
	for name, value := range hostHealth.BuildVars(linkedToken) {
		t.Setenv(name, value)
	}
	provider := llm.Provide(nil, llm.Roles{Embedder: service, Profiler: service})
	open := func() (ports.Models, error) {
		return hostmodel.New(llmtest.NewCaller(provider, connection.Call{ConnectionID: "Compute"}), clock.System{}), nil
	}
	srv := newServer(open, engine.Fetch{}, hosttest.NewQueue().EnqueueWork, nil)
	srv.Update(map[string]string{"source": "connection", "connections": `[{"connection":"Compute"}]`})
	return newHandler(srv, noPlaces, sourcehealth.New(health.NewClientFromEnv, console.Report))
}

func TestAConnectionRateLimitedWithAWaitPausesTheIndexingUntilTheWaitEnds(t *testing.T) {
	h := newConnectionHandler(t, limitedService{wait: 36 * time.Hour})
	texts := []searchsource.Text{{ChunkID: "1", Text: "Spring tide at the harbor"}}

	before := clock.System{}.Now()
	_, err := h.IndexTexts(t.Context(), searchsource.Place{}, texts)
	after := clock.System{}.Now()

	pause, isPause := errors.AsType[*searchsource.PauseError](err)
	if !isPause || pause.Until.Before(before.Add(36*time.Hour)) || pause.Until.After(after.Add(36*time.Hour)) {
		t.Fatalf("IndexTexts gave %v, want a pause of 36h from the call", err)
	}
	if _, queryErr := h.EmbedQueries(t.Context(), []string{"tide"}); !hasCode(queryErr, "unavailable") {
		t.Errorf("a query gave %v, want unavailable", queryErr)
	}
}

func TestAConnectionRateLimitedWithoutAWaitDoesNotPauseTheIndexing(t *testing.T) {
	h := newConnectionHandler(t, limitedService{wait: 0})

	_, err := h.IndexTexts(t.Context(), searchsource.Place{}, []searchsource.Text{{ChunkID: "1", Text: "Neap tide"}})

	if _, isPause := errors.AsType[*searchsource.PauseError](err); isPause || !hasCode(err, "failed_precondition") {
		t.Errorf("IndexTexts gave %v, want a failed precondition and no pause", err)
	}
}
