// Package listing reads the models and the reasoning levels an agent program reports, and keeps them.
package listing

import (
	"context"
	"errors"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/cache"
	"github.com/jiva-studio/numen/plugins/agents-acp/backend/acp"
	"github.com/jiva-studio/numen/plugins/agents-acp/backend/domain/agents"
)

// listLimit is how long a program has to open the session its models are read from. It is under the 30 s the
// core waits for a list, so a slow program lists no model and stays usable.
const listLimit = 25 * time.Second

// listLifetime is how long a listing stays current.
const listLifetime = 10 * time.Minute

// failureBackoff is how long a program that failed to list is left alone.
const failureBackoff = 30 * time.Second

// Models reads the models and the reasoning levels the program a command starts reports.
type Models interface {
	ListModels(ctx context.Context, command []string) (acp.SessionModels, error)
}

// Lister reads the listing of a program from a session and keeps it.
type Lister struct {
	models   Models
	listings *cache.Cache[acp.SessionModels]
}

// New returns a Lister that reads the listings of programs with models. It keeps them on disk,
// so a plugin that starts again within listLifetime reads them from there.
func New(models Models, source cache.Clock) (*Lister, error) {
	if models == nil || source == nil {
		return nil, errors.New("listing: a reader of models and a clock are required")
	}
	listings := cache.New[acp.SessionModels](
		"models",
		cache.WithTimeout(listLimit),
		cache.WithFailureBackoff(failureBackoff),
		cache.WithTTL(listLifetime),
		cache.WithDisk(true),
		cache.WithClock(source),
	)
	return &Lister{models: models, listings: listings}, nil
}

// GetListing returns the models the program of the agent reports, from the cache when they are kept. A
// failed read leaves the last listing of the cache, or none; a session that fails to close fails the read.
func (l *Lister) GetListing(ctx context.Context, agent agents.Agent) acp.SessionModels {
	listing, _, err := l.listings.Get(ctx, agent.GetKey(), func(ctx context.Context) (acp.SessionModels, error) {
		return l.readListing(ctx, agent)
	})
	if err != nil {
		return listing
	}
	return listing
}

func (l *Lister) readListing(ctx context.Context, agent agents.Agent) (acp.SessionModels, error) {
	asking, stop := context.WithTimeout(ctx, listLimit)
	defer stop()
	return l.models.ListModels(asking, agent.Command)
}
