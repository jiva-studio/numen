// Package shutdown is the order the things a window holds are release in.
//
// The application runs the steps as it stops, and the run they were made in
// runs them where it returns. They happen once, and an ask arriving while they
// run waits for them.
package shutdown

import (
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"sync"
)

// Sequence are what is release, first to last.
type Sequence struct {
	steps []func()
	once  sync.Once
}

// NewSequence is the steps, in the order they are to run.
func NewSequence(steps ...func()) *Sequence {
	return &Sequence{steps: steps}
}

// Run runs each step in turn. Every call after the first does nothing, and one
// arriving while the steps are running waits for them. A step that panics is
// reported on stderr and the next step runs.
func (s *Sequence) Run() {
	s.once.Do(func() {
		for _, step := range s.steps {
			runStep(step, os.Stderr)
		}
	})
}

func runStep(step func(), out io.Writer) {
	defer func() {
		if fault := recover(); fault != nil {
			if _, err := fmt.Fprintf(out, "shutdown: a step panicked: %v\n%s", fault, debug.Stack()); err != nil {
				return
			}
		}
	}()
	step()
}

// Report is a step that runs fn and hands its fault to report.
func Report(fn func() error, report func(error)) func() {
	return func() {
		if err := fn(); err != nil {
			report(err)
		}
	}
}

// Print returns the report that writes a fault to out as "name: fault", or
// "name: label: fault" when label is set.
func Print(out io.Writer, name, label string) func(error) {
	return func(err error) {
		message := fmt.Sprintf("%s: %v", name, err)
		if label != "" {
			message = fmt.Sprintf("%s: %s: %v", name, label, err)
		}
		if _, writeErr := fmt.Fprintln(out, message); writeErr != nil {
			return
		}
	}
}
