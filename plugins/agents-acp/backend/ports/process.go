package ports

import (
	"context"
	"time"
)

// Transport carries the lines of a protocol between the client and an agent program.
type Transport interface {
	Send(line []byte) error
	// Receive returns the next line, valid until the next call, and io.EOF when the output has ended.
	Receive() ([]byte, error)
}

// Lifecycle is a running agent program: its folder, its error output and its end.
type Lifecycle interface {
	Dir() string
	Stderr() string
	Close() error
}

// Process is an agent program the client talks to line by line.
type Process interface {
	Transport
	Lifecycle
}

// Launcher starts the program of an agent in a folder of its own. The program runs until ctx ends or
// the process is closed.
type Launcher interface {
	Launch(ctx context.Context, program string, command []string) (Process, error)
}

// Timer waits for time to pass. A session whose turn is canceled waits on it for the program to end the
// turn before it stops the program.
type Timer interface {
	// StartTimer returns a channel that receives the time once d has passed.
	StartTimer(d time.Duration) <-chan time.Time
}
