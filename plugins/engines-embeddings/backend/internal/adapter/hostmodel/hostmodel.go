// Package hostmodel asks the host for vectors through the operations llm.embed and llm.profile. The host
// picks the connection that answers.
package hostmodel

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/llm"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/domain/model"
	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/ports"
)

// Models adapts the connections of the host to the port of the use case.
type Models struct {
	caller connection.Caller
	clock  ports.Clock
}

// New returns Models that call through caller and read the time of a limit from clock.
func New(caller connection.Caller, clock ports.Clock) Models {
	return Models{caller: caller, clock: clock}
}

// OpenFromHost returns the opening of the connections of the host that endpoint names when it is opened.
func OpenFromHost(endpoint func() (hostcall.Endpoint, error), clock ports.Clock) ports.OpenModels {
	return func() (ports.Models, error) {
		host, err := endpoint()
		if err != nil {
			return nil, err
		}
		return New(connection.NewClient(http.DefaultClient, host.BaseURL, host.Token), clock), nil
	}
}

// Embed returns one vector per text. A query is embedded as a person's action and a document in the
// background.
func (m Models) Embed(ctx context.Context, role model.Role, texts []string) ([][]float32, error) {
	priority := connection.PriorityBackground
	if role == model.RoleQuery {
		priority = connection.PriorityInteractive
	}
	result, err := llm.Embed(ctx, m.caller, &llm.EmbedRequest{Texts: texts}, priority)
	if err != nil {
		return nil, m.readError(err)
	}
	vectors := make([][]float32, len(result.GetVectors()))
	for i, one := range result.GetVectors() {
		vectors[i] = one.GetValues()
	}
	return vectors, nil
}

func (m Models) GetEmbeddingProfile(ctx context.Context) (model.ConnectionProfile, error) {
	profile, err := llm.GetProfile(ctx, m.caller)
	if err != nil {
		return model.ConnectionProfile{}, m.readError(err)
	}
	return model.ConnectionProfile{
		Model: profile.GetModel(), Source: profile.GetSource(), Pooling: profile.GetPooling(),
		QueryPrefix: profile.GetQueryPrefix(), DocumentPrefix: profile.GetDocumentPrefix(),
		Dimensions: int(profile.GetWidth()), MaxTokens: int(profile.GetMaxTokens()),
	}, nil
}

func (m Models) readError(err error) error {
	var failed *connection.AllFailedError
	var stopped *connection.StoppedError
	switch {
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return err
	case errors.As(err, &failed) && isRateLimited(failed):
		return ports.LimitReachedError{Until: m.clock.Now().Add(getShortestWait(failed)), Err: err}
	case errors.Is(err, connection.ErrNoConnection):
		return ports.ConnectionError{Err: ports.ErrNoConnection}
	case errors.As(err, &failed), errors.As(err, &stopped):
		return ports.ConnectionError{Err: err}
	}
	return err
}

func isRateLimited(failed *connection.AllFailedError) bool {
	for _, one := range failed.Failures {
		if one.Code != connection.ReasonRateLimited || one.RetryAfter <= 0 {
			return false
		}
	}
	return len(failed.Failures) > 0
}

func getShortestWait(failed *connection.AllFailedError) time.Duration {
	shortest := failed.Failures[0].RetryAfter
	for _, one := range failed.Failures[1:] {
		shortest = min(shortest, one.RetryAfter)
	}
	return shortest
}
