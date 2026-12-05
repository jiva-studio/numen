// Package listing reads the models and the reasoning levels an agent program reports, and keeps them.
package listing

import (
	"context"
	"errors"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/cache"
	"github.com/jiva-studio/numen/plugins/agents-acp/backend/domain/acp"
	"github.com/jiva-studio/numen/plugins/agents-acp/backend/domain/agents"
)

// listLimit is how long a program has to open the session its models are read from.
const listLimit = 15 * time.Second

// failureBackoff is how long a program that failed to list is left alone.
const failureBackoff = 30 * time.Second

// Lister reads the listing of a program from a session and keeps it.
type Lister struct {
	launcher acp.Launcher
	timer    acp.Timer
	listings *cache.Cache[acp.SessionModels]
}

// New returns a Lister that starts programs with launcher, whose sessions wait on timer. When isAsync is
// set, a program whose listing is not kept yet is listed with none and read in the background.
func New(launcher acp.Launcher, timer acp.Timer, source cache.Clock, isAsync bool) (*Lister, error) {
	if launcher == nil || timer == nil || source == nil {
		return nil, errors.New("listing: a launcher, a timer and a clock are required")
	}
	listings := cache.New[acp.SessionModels](
		"models",
		cache.WithTimeout(listLimit),
		cache.WithFailureBackoff(failureBackoff),
		cache.WithAsync(isAsync),
		cache.WithClock(source),
	)
	return &Lister{launcher: launcher, timer: timer, listings: listings}, nil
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

func (l *Lister) readListing(ctx context.Context, agent agents.Agent) (listing acp.SessionModels, err error) {
	asking, stop := context.WithTimeout(ctx, listLimit)
	defer stop()
	session, err := acp.Open(asking, l.launcher, l.timer, acp.Start{Command: agent.Command, Servers: nil, Log: nil})
	if err != nil {
		return acp.SessionModels{}, err
	}
	defer func() { err = errors.Join(err, session.Close(ctx)) }()
	return session.GetListing(), nil
}
