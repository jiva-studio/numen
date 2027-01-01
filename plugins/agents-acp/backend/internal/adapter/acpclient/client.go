// Package acpclient is the client side of the Agent Client Protocol: JSON-RPC 2.0 over the standard
// streams of an agent program. It opens a session with the program, sets the model and the reasoning
// level, sends prompt turns and reports the session updates of each turn. The client offers the agent
// no file system and no terminal, and offers the MCP servers it is given.
package acpclient

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/plugins/agents-acp/backend/acp"
	"github.com/jiva-studio/numen/plugins/agents-acp/backend/ports"
)

// Client opens sessions with agent programs it starts through a launcher.
type Client struct {
	launcher ports.Launcher
	timer    ports.Timer
}

// NewClient returns a client that starts programs with launcher, whose sessions wait on timer.
func NewClient(launcher ports.Launcher, timer ports.Timer) *Client {
	return &Client{launcher: launcher, timer: timer}
}

// OpenSession starts the program and opens a session with it. The program outlives ctx, which bounds
// the opening alone; Close ends it.
func (c *Client) OpenSession(ctx context.Context, start acp.Start) (ports.Session, error) {
	session, err := openSession(ctx, c.launcher, c.timer, start)
	if err != nil {
		return nil, err
	}
	return session, nil
}

// ListModels opens a session with the program the command starts, reads the models and the reasoning
// levels it reports, and closes the session. A session that fails to close fails the read.
func (c *Client) ListModels(ctx context.Context, command []string) (listing acp.SessionModels, err error) {
	session, err := openSession(ctx, c.launcher, c.timer, acp.Start{Command: command, Servers: nil, Log: nil, ResumeID: "", ResumeModel: ""})
	if err != nil {
		return acp.SessionModels{}, err
	}
	defer func() { err = errors.Join(err, session.Close(ctx)) }()
	return session.GetListing(), nil
}
