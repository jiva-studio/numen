//go:build unix

package process

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock"
)

func runTestProgram(ctx context.Context, command []string, arguments ...string) ([]byte, error) {
	out, combined, err := NewRunner(nil).Run(ctx, command, nil, nil, arguments...)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		return nil, errors.New(combined)
	}
	return out, nil
}

func waitFor(t *testing.T, what string, holds func() bool) {
	t.Helper()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	deadline := time.After(30 * time.Second)
	for {
		if holds() {
			return
		}
		select {
		case <-ticker.C:
		case <-deadline:
			t.Fatalf("%s did not happen", what)
		}
	}
}

func isAlive(pid int) bool {
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

func readPID(path string) (int, bool) {
	raw, err := os.ReadFile(path)
	if err != nil || !strings.HasSuffix(string(raw), "\n") {
		return 0, false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	return pid, err == nil
}

func spawningScript(t *testing.T) []string {
	t.Helper()
	pos := filepath.Join(t.TempDir(), "tool")
	body := "#!/bin/sh\nsleep 600 >/dev/null 2>&1 &\necho $! > \"$1/child.tmp\"\n" +
		"mv \"$1/child.tmp\" \"$1/child\"\nwait\n"
	if err := os.WriteFile(pos, []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
	return []string{pos}
}

// Canceling a run ends the process the tool started as well as the tool, and
// the call returns without waiting for either to finish by itself.
func TestCancelingARunEndsEveryProcessTheToolStarted(t *testing.T) {
	folder := t.TempDir()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	returned := make(chan error, 1)
	go func() {
		_, err := runTestProgram(ctx, spawningScript(t), folder)
		returned <- err
	}()

	var child int
	waitFor(t, "the tool starting its child", func() bool {
		pid, ok := readPID(filepath.Join(folder, "child"))
		child = pid
		return ok
	})
	if !isAlive(child) {
		t.Fatal("the child was not running before the cancel")
	}
	cancel()

	select {
	case err := <-returned:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("a canceled run answered %v", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("a canceled run did not return")
	}
	waitFor(t, "the child ending", func() bool { return !isAlive(child) })
}

// A folder the tool's child was writing in can be removed once the run is
// canceled.
func TestTheFolderOfACanceledRunCanBeRemoved(t *testing.T) {
	folder := t.TempDir()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	isDone := make(chan struct{})
	go func() {
		defer close(isDone)
		if _, err := runTestProgram(ctx, spawningScript(t), folder); err == nil {
			t.Error("a canceled run reported no error")
		}
	}()
	waitFor(t, "the tool starting its child", func() bool {
		_, ok := readPID(filepath.Join(folder, "child"))
		return ok
	})
	cancel()
	<-isDone
	if err := os.RemoveAll(folder); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(folder); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the folder is still there: %v", err)
	}
}

// A run that ends by itself is unchanged: its output is returned, and a failure
// carries the last line the tool printed.
func TestARunThatEndsByItselfAnswersAsBefore(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "good")
	bad := filepath.Join(dir, "bad")
	if err := os.WriteFile(good, []byte("#!/bin/sh\necho fine\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bad, []byte("#!/bin/sh\necho no good >&2\nexit 3\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	out, err := runTestProgram(t.Context(), []string{good})
	if err != nil || strings.TrimSpace(string(out)) != "fine" {
		t.Errorf("a run that succeeded answered %q, %v", out, err)
	}
	_, err = runTestProgram(t.Context(), []string{bad})
	if err == nil || !strings.Contains(err.Error(), "no good") {
		t.Errorf("a run that failed answered %v", err)
	}

	var into bytes.Buffer
	streamed, combined, err := newTestRunner().Run(t.Context(), []string{"sh", "-c", "printf 'into-buf'"}, nil, &into)
	if err != nil || into.String() != "into-buf" || len(streamed) != 0 || combined != "" {
		t.Errorf("Run with into answered (%q, %q, %v), into=%q", streamed, combined, err, into.String())
	}

	stdoutOnly, combinedOut, err := newTestRunner().Run(t.Context(), []string{"sh", "-c", "printf 'stdout-only'"}, nil, nil)
	if err != nil || string(stdoutOnly) != "stdout-only" || combinedOut != "stdout-only" {
		t.Errorf("Run stdout-only answered (%q, %q, %v)", stdoutOnly, combinedOut, err)
	}

	bothOut, combinedStderr, err := newTestRunner().Run(t.Context(), []string{"sh", "-c", "printf 'out-bytes'; printf '!' >&2"}, nil, nil)
	if err != nil || string(bothOut) != "out-bytes" || combinedStderr != "!" {
		t.Errorf("Run stdout+1B stderr answered (%q, %q, %v)", bothOut, combinedStderr, err)
	}
}

// A process group gives the command a wait delay of stopGrace.
func TestSetProcessGroupSetsWaitDelay(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), "true")
	setProcessGroup(t.Context(), cmd, clock.System{}, func(string, error) {})
	if cmd.WaitDelay != 5*time.Second {
		t.Errorf("WaitDelay is %v, want %v", cmd.WaitDelay, 5*time.Second)
	}
}

// Canceling a process that has already finished reports that it is done.
func TestSetProcessGroup_CancelFinishedProcess(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), "true")
	setProcessGroup(t.Context(), cmd, clock.System{}, func(string, error) {})
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	err := cmd.Cancel()
	if !errors.Is(err, os.ErrProcessDone) {
		t.Errorf("canceling finished process answered %v, want %v", err, os.ErrProcessDone)
	}
}

func TestGraceTimerIgnoresAProcessGroupThatExited(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), "cat")
	timer := &heldTimer{}
	setProcessGroup(t.Context(), cmd, timer, func(what string, err error) {
		t.Errorf("unexpected report after process exit: %s: %v", what, err)
	})
	input, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	cancelErr := cmd.Cancel()
	closeErr := input.Close()
	waitErr := cmd.Wait()
	if cancelErr != nil || closeErr != nil || cmd.ProcessState == nil {
		t.Fatalf("cancel = %v, close = %v, wait = %v, want a stopped command", cancelErr, closeErr, waitErr)
	}
	kill := timer.getKill()
	if kill == nil {
		t.Fatal("no kill was scheduled")
	}
	kill()
}

func TestGraceTimerReportsNoFailureWhenItStopsTheGroup(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), "sh", "-c", "trap '' TERM; echo ready; exec cat")
	timer := &heldTimer{}
	setProcessGroup(t.Context(), cmd, timer, func(what string, err error) {
		t.Errorf("unexpected report after stopping the group: %s: %v", what, err)
	})
	input, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := input.Close(); err != nil {
			t.Error(err)
		}
		if err := cmd.Wait(); err == nil {
			t.Error("the command exited normally after the kill")
		}
	}()
	var ready [6]byte
	if _, err := io.ReadFull(output, ready[:]); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Cancel(); err != nil {
		t.Fatal(err)
	}
	kill := timer.getKill()
	if kill == nil {
		t.Fatal("no kill was scheduled")
	}
	kill()
}

func newTestRunner() Runner {
	return NewRunner(clock.System{})
}

// heldTimer holds what a canceled run schedules until the test fires it.
type heldTimer struct {
	mu        sync.Mutex
	scheduled func()
	delay     time.Duration
}

func (h *heldTimer) Schedule(d time.Duration, fn func()) func() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.scheduled, h.delay = fn, d
	return func() bool {
		h.mu.Lock()
		defer h.mu.Unlock()
		stopped := h.scheduled != nil
		h.scheduled = nil
		return stopped
	}
}

func (h *heldTimer) getKill() func() {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.scheduled
}

// A tool that ignores the polite stop is ended, with its children, when the grace has passed.
func TestAToolThatIgnoresTheStopIsKilledWhenTheGraceHasPassed(t *testing.T) {
	folder := t.TempDir()
	tool := filepath.Join(t.TempDir(), "stubborn")
	body := "#!/bin/sh\ntrap '' TERM\nsleep 600 >/dev/null 2>&1 &\necho $! > \"$1/child.tmp\"\n" +
		"mv \"$1/child.tmp\" \"$1/child\"\nwhile :; do sleep 1; done\n"
	if err := os.WriteFile(tool, []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
	timer := &heldTimer{}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	returned := make(chan error, 1)
	go func() {
		_, _, err := NewRunner(timer).Run(ctx, []string{tool}, nil, nil, folder)
		returned <- err
	}()
	var child int
	waitFor(t, "the tool starting its child", func() bool {
		pid, ok := readPID(filepath.Join(folder, "child"))
		child = pid
		return ok
	})
	cancel()
	waitFor(t, "the kill being scheduled", func() bool { return timer.getKill() != nil })
	if timer.delay != stopGrace {
		t.Errorf("the kill waits %v, want %v", timer.delay, stopGrace)
	}
	if !isAlive(child) {
		t.Fatal("the child ended before the grace passed")
	}
	timer.getKill()()
	select {
	case err := <-returned:
		if err == nil {
			t.Error("a killed run answered no error")
		}
	case <-time.After(30 * time.Second):
		t.Fatal("the run did not return after the kill")
	}
	waitFor(t, "the child ending", func() bool { return !isAlive(child) })
}

// A tool that ends on the polite stop while its child ignores it and holds the output streams is
// still ended with the child when the grace has passed, after the run has returned.
func TestAKillOfTheGroupStillEndsAChildThatIgnoresTheStopAfterTheRunReturns(t *testing.T) {
	folder := t.TempDir()
	tool := filepath.Join(t.TempDir(), "leaver")
	body := "#!/bin/sh\n(trap '' TERM; exec sleep 600) &\necho $! > \"$1/child.tmp\"\n" +
		"mv \"$1/child.tmp\" \"$1/child\"\nwait\n"
	if err := os.WriteFile(tool, []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
	timer := &heldTimer{}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	returned := make(chan struct{})
	go func() {
		defer close(returned)
		if _, _, err := NewRunner(timer).Run(ctx, []string{tool}, nil, nil, folder); err == nil {
			t.Error("a canceled run reported no error")
		}
	}()
	var child int
	waitFor(t, "the tool starting its child", func() bool {
		pid, ok := readPID(filepath.Join(folder, "child"))
		child = pid
		return ok
	})
	cancel()
	select {
	case <-returned:
	case <-time.After(30 * time.Second):
		t.Fatal("the run did not return")
	}
	if !isAlive(child) {
		t.Fatal("the child ended without the kill")
	}
	kill := timer.getKill()
	if kill == nil {
		t.Fatal("no kill was scheduled")
	}
	kill()
	waitFor(t, "the child ending", func() bool { return !isAlive(child) })
}
