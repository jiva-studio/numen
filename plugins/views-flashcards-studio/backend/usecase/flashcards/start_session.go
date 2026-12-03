package flashcards

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/ports"
)

// StartedSession is the cards of a session in the order they are asked, and the name of the run their
// answers go to.
type StartedSession struct {
	Run     string
	Session SessionResult
}

// StartSession builds a session and opens the run that keeps its answers, which stays the run open on
// the vault until the next session starts.
type StartSession struct {
	session Session
	log     *Log
	runs    *RunRegistry
	now     ports.Clock
}

// NewStartSession returns the use case over the session, the log the run is opened in and the registry
// that keeps the run open on its vault. The run begins at the time now gives.
func NewStartSession(session Session, log *Log, runs *RunRegistry, now ports.Clock) StartSession {
	return StartSession{session: session, log: log, runs: runs, now: now}
}

// Execute builds the session of the scope and opens its run.
func (u StartSession) Execute(ctx context.Context, v domain.Vault, scope Scope) (StartedSession, error) {
	session, err := u.session.Execute(ctx, v, scope)
	if err != nil {
		return StartedSession{}, err
	}
	run, err := u.runs.Open(ctx, *u.log, v, u.now)
	if err != nil {
		return StartedSession{}, err
	}
	return StartedSession{Run: run.GetName(), Session: session}, nil
}
