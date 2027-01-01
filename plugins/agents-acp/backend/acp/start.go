package acp

// Server is an MCP server over HTTP that the session offers the agent, with the token it is reached with.
type Server struct {
	Name  string
	URL   string
	Token string
}

// Log receives the warnings of a session.
type Log interface {
	Warn(message string, args ...any)
}

// Start is what a session is opened with: the command of the program, the MCP servers of the session and the
// log of its warnings. Without a log, the session writes no warning.
type Start struct {
	Command     []string
	Servers     []Server
	Log         Log
	ResumeID    string
	ResumeModel string
}

// Handler receives the updates of a turn and decides the permission requests of the agent.
type Handler interface {
	HandleUpdate(update Update) error
	// IsAllowed reports whether the agent may call the tool of the name.
	IsAllowed(tool string) bool
}
