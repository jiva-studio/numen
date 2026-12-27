package process

import (
	"errors"
	"io"
	"os/exec"
	"testing"

	"github.com/jiva-studio/numen/plugins/agents-claude/backend/ports"
)

func TestALaunchedProgramReturnsItsOutputItsErrorTextAndItsExitCode(t *testing.T) {
	script := writeScript(t, "claude", "cat\necho 'not signed in' >&2\nexit 2\n")

	started, err := Launcher{}.Launch(t.Context(), ports.Launch{Command: script, Input: "question\n"})
	if err != nil {
		t.Fatal(err)
	}
	output, readErr := io.ReadAll(started.Output())
	waitErr := started.Wait()

	if readErr != nil || string(output) != "question\n" {
		t.Errorf("output = %q, %v", output, readErr)
	}
	if exit, isExit := errors.AsType[*exec.ExitError](waitErr); !isExit || exit.ExitCode() != 2 {
		t.Errorf("Wait = %v, want the exit code 2", waitErr)
	}
	if started.Stderr() != "not signed in\n" {
		t.Errorf("error text = %q", started.Stderr())
	}
}
