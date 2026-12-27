package process

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/jiva-studio/numen/plugins/agents-antigravity/backend/usecase/task"
)

func TestAStartedProgramReturnsItsOutputItsErrorTextAndItsExitCode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fixture is a shell script")
	}
	script := filepath.Join(t.TempDir(), "agy")
	if err := os.WriteFile(script, []byte("#!/bin/sh\ncat\necho 'not signed in' >&2\nexit 2\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	started, err := Launcher{}.Start(t.Context(), task.Command{Path: script, Stdin: "question\n"})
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
