package ports

import (
	"context"

	"github.com/jiva-studio/numen/plugins/agents-acp/backend/acp"
)

// Session is an open session with an agent program started for it alone.
type Session interface {
	SessionLifecycle
	// GetReference returns the agent's session ID and whether the agent restored it.
	GetReference() (id string, isResumed bool)
	// SetModel makes the agent answer with the model. An empty model or the current one changes nothing.
	SetModel(ctx context.Context, model string) error
	// SetReasoning makes the agent think at the level. A level the agent does not report changes nothing.
	SetReasoning(ctx context.Context, level string) error
	// Prompt sends the texts as one turn, passes each update of the turn to handler, and returns the stop
	// reason of the program. A turn whose context ends is canceled in the program.
	Prompt(ctx context.Context, texts []string, handler acp.Handler) (acp.StopReason, error)
}

// SessionLifecycle ends an open session or stops its program.
type SessionLifecycle interface {
	// Close ends the session, then the program.
	Close(ctx context.Context) error
	// Stop ends the program without ending the session first.
	Stop() error
}

// Sessions opens sessions with agent programs.
type Sessions interface {
	// OpenSession starts the program the start names and opens a session with it. The program outlives ctx,
	// which bounds the opening alone.
	OpenSession(ctx context.Context, start acp.Start) (Session, error)
}
