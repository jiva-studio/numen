package shell

import (
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/usecase/run"
)

func TestAWindowKeepsTheListOfWorkItWasBuiltOver(t *testing.T) {
	tasks := run.NewTasks()
	if NewWindow(testWindow, tasks).Tasks != tasks {
		t.Error("a window built over a list keeps another")
	}
}
