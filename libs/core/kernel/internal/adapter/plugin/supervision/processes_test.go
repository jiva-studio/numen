package supervision

import (
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/process"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/transport"
)

type countingCloser struct{ closes int }

func (c *countingCloser) Close() error {
	c.closes++
	return nil
}

func TestCloseStdinClosesOnlyThePipeOfTheGivenProcess(t *testing.T) {
	processes := &Processes{}
	older, newer := &countingCloser{}, &countingCloser{}
	processes.HoldStdin("p", 1, older)
	processes.HoldStdin("p", 2, newer)

	processes.CloseStdin("p", 1)

	if older.closes != 1 || newer.closes != 0 {
		t.Errorf("the pipes were closed %d and %d times, want the one of process 1 once", older.closes, newer.closes)
	}
}

func TestCloseAllStdinsReturnsNoErrorForPipesThatClose(t *testing.T) {
	processes := &Processes{}
	first, second := &countingCloser{}, &countingCloser{}
	processes.HoldStdin("p", 1, first)
	processes.HoldStdin("q", 2, second)

	if err := processes.CloseAllStdins(); err != nil {
		t.Errorf("CloseAllStdins() = %v, want no error", err)
	}
	if first.closes != 1 || second.closes != 1 {
		t.Errorf("the pipes were closed %d and %d times, want each once", first.closes, second.closes)
	}
}

func TestGetProcessLimitsReturnsTheLimitsThatAreSet(t *testing.T) {
	processes := &Processes{}
	want := process.Limits{CPULimitSeconds: 60}

	processes.SetProcessLimits(want)

	if got := processes.GetProcessLimits(); got != want {
		t.Errorf("the limits of a launch are %+v, want %+v", got, want)
	}
}

func TestDropRemovesTheEndpointOfAPlugin(t *testing.T) {
	supervisors := NewSupervisors(func(error) {}, func(string) {})
	supervisors.SetEndpoint("p", transport.Endpoint{Host: "127.0.0.1", Port: 4321, Token: "old"})

	supervisors.Drop("p")

	if endpoint, isKnown := supervisors.GetEndpoint("p"); isKnown {
		t.Errorf("the endpoint %+v is known after the drop", endpoint)
	}
}
