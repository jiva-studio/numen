// Package process runs external programs in process groups of their own.
package process

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
)

const stopGrace = 5 * time.Second

// Timer runs a function once a duration has passed. The returned stop prevents the run and reports whether it
// did.
type Timer interface {
	Schedule(d time.Duration, fn func()) func() bool
}

// Runner finds and runs external programs on the machine.
type Runner struct {
	timer Timer
}

// NewRunner returns a runner that escalates the stop of a canceled command through timer.
func NewRunner(timer Timer) Runner {
	return Runner{timer: timer}
}

// LookPath returns the program the host provisioned for file when it is on this machine, and otherwise searches
// for an executable named file in the directories named by the PATH environment variable.
func (Runner) LookPath(file string) (string, error) {
	if provisioned := os.Getenv(getProvisionedVariable(file)); provisioned != "" {
		if info, err := os.Stat(provisioned); err == nil && info.Mode().IsRegular() {
			return provisioned, nil
		}
	}
	return exec.LookPath(file)
}

func getProvisionedVariable(file string) string {
	switch file {
	case "yt-dlp":
		return "NUMEN_YT_DLP"
	case "ffmpeg":
		return "NUMEN_FFMPEG"
	default:
		return ""
	}
}

// Environ returns a copy of strings representing the environment, in the form "key=value".
func (Runner) Environ() []string {
	return hostcall.GetChildEnvironment()
}

// Run executes command with arguments and env, streaming stdout to into when non-nil.
func (r Runner) Run(
	ctx context.Context, command, env []string, into io.Writer, arguments ...string,
) (stdout []byte, combined string, err error) {
	running := exec.CommandContext(ctx, command[0],
		append(append([]string(nil), command[1:]...), arguments...)...)
	running.Env = env
	if env == nil {
		running.Env = hostcall.GetChildEnvironment()
	}
	timer := r.timer
	if timer == nil {
		timer = clock.System{}
	}
	setProcessGroup(ctx, running, timer, r.ReportError)
	var out, response bytes.Buffer
	running.Stdout, running.Stderr = &out, &response
	if into != nil {
		running.Stdout = into
	}
	err = running.Run()
	if response.Len() > 0 {
		return out.Bytes(), response.String(), err
	}
	return out.Bytes(), out.String(), err
}

// ReportError writes a diagnostic message to standard error.
func (Runner) ReportError(what string, err error) {
	// gomutants:disable-next-line STATEMENT_REMOVE reason="Diagnostic log to os.Stderr has no observable effect on callers."
	fmt.Fprintf(os.Stderr, "tools-media-importer: %s: %v\n", what, err)
}
