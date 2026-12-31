package codexcli

import (
	"errors"
	"io"
	"io/fs"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/plugins/agents-codex/backend/usecase/task"
)

func TestLaunchingAMissingProgramReturnsTheStartError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing")
	proc, err := Launcher{}.Start(t.Context(), task.Command{Path: path})
	if proc != nil || !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Start = %v, %v, want a missing executable error", proc, err)
	}
}

func TestAStartedProgramReturnsItsOutputItsErrorTextAndItsExitCode(t *testing.T) {
	script := writeScript(t, "codex", "echo answer\necho 'not signed in' >&2\nexit 2\n")

	process, err := Launcher{}.Start(t.Context(), task.Command{Path: script})
	if err != nil {
		t.Fatal(err)
	}
	output, readErr := io.ReadAll(process.Output())
	waitErr := process.Wait()

	if readErr != nil || string(output) != "answer\n" {
		t.Errorf("output = %q, %v", output, readErr)
	}
	if exit, isExit := errors.AsType[*exec.ExitError](waitErr); !isExit || exit.ExitCode() != 2 {
		t.Errorf("Wait = %v, want the exit code 2", waitErr)
	}
	if process.Stderr() != "not signed in\n" {
		t.Errorf("error text = %q", process.Stderr())
	}
}

func TestTheProgramGetsOnlyTheEnvironmentOfItsCommand(t *testing.T) {
	t.Setenv(hostcall.PluginTokenEnv, "plugin-token")
	t.Setenv("ORCHARD", "inherited")
	script := writeScript(t, "codex", "printf '%s:%s' \"$ORCHARD\" \"$NUMEN_PLUGIN_TOKEN\"\n")
	for _, tc := range []struct {
		env  []string
		want string
	}{
		{nil, "inherited:"},
		{[]string{"ORCHARD=explicit"}, "explicit:"},
	} {
		process, err := Launcher{}.Start(t.Context(), task.Command{Path: script, Env: tc.env})
		if err != nil {
			t.Fatal(err)
		}
		output, readErr := io.ReadAll(process.Output())
		if err := process.Wait(); err != nil || readErr != nil || string(output) != tc.want {
			t.Errorf("environment %v gave %q, read %v, wait %v, want %q", tc.env, output, readErr, err, tc.want)
		}
	}
}
