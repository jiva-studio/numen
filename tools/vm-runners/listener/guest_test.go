package main

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

type recordingBackend struct {
	Backend
	scripts []string
	input   []string
	outputs []string
	errs    []error
}

func (b *recordingBackend) RunCommand(_ context.Context, _ Instance, script, stdin string) (string, error) {
	idx := len(b.scripts)
	b.scripts = append(b.scripts, script)
	b.input = append(b.input, stdin)
	var out string
	if idx < len(b.outputs) {
		out = b.outputs[idx]
	}
	var err error
	if idx < len(b.errs) {
		err = b.errs[idx]
	}
	return out, err
}

func TestQuoteShellTextKeepsASingleQuote(t *testing.T) {
	if got, want := quoteShellText("it's"), `'it'\''s'`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestMacGuestStartsTheRunnerInTheSessionOfTheUser(t *testing.T) {
	backend := &recordingBackend{}
	guest := PosixGuest{RunnerDir: "/Users/admin/actions-runner", InSession: true}
	if err := guest.StartRunner(t.Context(), backend, Instance{Name: "job"}, "secret-config"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(backend.scripts[0], "/dev/console") {
		t.Errorf("the runner does not wait for the user to sign in: %s", backend.scripts[0])
	}
	script := backend.scripts[len(backend.scripts)-1]
	for _, want := range []string{`launchctl asuser "$(id -u)"`, "/Users/admin/actions-runner", "run.sh"} {
		if !strings.Contains(script, want) {
			t.Errorf("the script lacks %q: %s", want, script)
		}
	}
	if strings.Contains(script, "secret-config") {
		t.Error("the configuration is in the command line")
	}
	if backend.input[len(backend.input)-1] != "secret-config" {
		t.Errorf("the configuration is not sent on the input: %q", backend.input[len(backend.input)-1])
	}
}

func TestHasTaskFinishedWaitsForTheRunnerToRunAndEnd(t *testing.T) {
	cases := []struct {
		name, listing string
		want          bool
	}{
		{"never ran", "Status:    Ready\r\nLast Result:    267011", false},
		{"queued", "Status:    Queued\r\nLast Result:    0", false},
		{"running", "Status:    Running\r\nLast Result:    267009", false},
		{"ended", "Status:    Ready\r\nLast Result:    0", true},
		{"no last result", "Status:    Ready\r\n", false},
		{"no output", "", false},
	}
	for _, c := range cases {
		if got := hasTaskFinished(c.listing); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestPosixGuestStartRunnerReportsConsoleWaitFailure(t *testing.T) {
	waitErr := errors.New("console timeout")
	backend := &recordingBackend{
		outputs: []string{"  no console user  \n"},
		errs:    []error{waitErr},
	}
	guest := PosixGuest{RunnerDir: "/Users/admin/actions-runner", InSession: true}

	err := guest.StartRunner(t.Context(), backend, Instance{Name: "job"}, "jit-data")
	if !errors.Is(err, waitErr) || !strings.Contains(err.Error(), "no console user") {
		t.Fatalf("got %v, want wrapped wait error with output", err)
	}
	if len(backend.scripts) != 1 {
		t.Errorf("ran %d commands, want 1", len(backend.scripts))
	}
}

func TestPosixGuestStartRunnerWithoutSessionAndLaunchFailure(t *testing.T) {
	backend := &recordingBackend{}
	guest := PosixGuest{RunnerDir: "/opt/runner", InSession: false}

	if err := guest.StartRunner(t.Context(), backend, Instance{Name: "job"}, "jit-data"); err != nil {
		t.Fatal(err)
	}
	if len(backend.scripts) != 1 {
		t.Fatalf("ran %d commands, want 1", len(backend.scripts))
	}
	if strings.Contains(backend.scripts[0], "launchctl") || !strings.Contains(backend.scripts[0], "/opt/runner") {
		t.Errorf("unexpected script: %s", backend.scripts[0])
	}
	if backend.input[0] != "jit-data" {
		t.Errorf("stdin = %q, want jit-data", backend.input[0])
	}

	launchErr := errors.New("ssh error")
	failBackend := &recordingBackend{
		outputs: []string{"  permission denied \n"},
		errs:    []error{launchErr},
	}
	err := guest.StartRunner(t.Context(), failBackend, Instance{Name: "job"}, "jit-data")
	if !errors.Is(err, launchErr) || !strings.Contains(err.Error(), "permission denied") {
		t.Fatalf("got %v, want wrapped launch error with output", err)
	}
}

func TestPosixGuestChecksMarkerAndReadsLog(t *testing.T) {
	guest := PosixGuest{RunnerDir: "/opt/runner"}

	okBackend := &recordingBackend{}
	isComplete, err := guest.IsRunnerDone(t.Context(), okBackend, Instance{Name: "job"})
	if err != nil || !isComplete {
		t.Fatalf("got (%v, %v), want (true, nil)", isComplete, err)
	}
	if okBackend.scripts[0] != "test -f /tmp/runner-done" {
		t.Errorf("unexpected script: %s", okBackend.scripts[0])
	}

	missingBackend := &recordingBackend{errs: []error{errors.New("exit 1")}}
	isComplete, err = guest.IsRunnerDone(t.Context(), missingBackend, Instance{Name: "job"})
	if err != nil || isComplete {
		t.Fatalf("got (%v, %v), want (false, nil)", isComplete, err)
	}

	logBackend := &recordingBackend{outputs: []string{"  line1\nline2  \n"}}
	logText := guest.ReadRunnerLog(t.Context(), logBackend, Instance{Name: "job"})
	if logText != "line1\nline2" || !strings.Contains(logBackend.scripts[0], "/opt/runner/_diag") {
		t.Errorf("got log %q with script %q", logText, logBackend.scripts[0])
	}
}

func TestWindowsGuestLifecycle(t *testing.T) {
	guest := WindowsGuest{RunnerDir: `C:\actions-runner`, Home: `C:\Users\admin`, User: "admin"}

	backend := &recordingBackend{}
	if err := guest.StartRunner(t.Context(), backend, Instance{Name: "win"}, "win-jit"); err != nil {
		t.Fatal(err)
	}
	if len(backend.scripts) != 4 {
		t.Fatalf("ran %d steps, want 4", len(backend.scripts))
	}
	if backend.input[0] != "win-jit" || !strings.Contains(backend.input[1], "ACTIONS_RUNNER_INPUT_JITCONFIG") {
		t.Errorf("unexpected step inputs: %v", backend.input)
	}
	if !strings.Contains(backend.scripts[2], "schtasks /create") || !strings.Contains(backend.scripts[3], "schtasks /run") {
		t.Errorf("unexpected schtasks commands: %v", backend.scripts[2:])
	}

	stepErr := errors.New("schtasks failed")
	failBackend := &recordingBackend{
		outputs: []string{"", " access denied \n"},
		errs:    []error{nil, stepErr},
	}
	err := guest.StartRunner(t.Context(), failBackend, Instance{Name: "win"}, "win-jit")
	if !errors.Is(err, stepErr) || !strings.Contains(err.Error(), "access denied") || len(failBackend.scripts) != 2 {
		t.Fatalf("got err=%v after %d steps", err, len(failBackend.scripts))
	}

	readyBackend := &recordingBackend{outputs: []string{"Status: Ready\r\nLast Result: 0\r\n"}}
	isFinished, err := guest.IsRunnerDone(t.Context(), readyBackend, Instance{Name: "win"})
	if err != nil || !isFinished {
		t.Fatalf("got (%v, %v), want (true, nil)", isFinished, err)
	}

	runningBackend := &recordingBackend{outputs: []string{"Status: Running\r\nLast Result: 267009\r\n"}}
	isFinished, err = guest.IsRunnerDone(t.Context(), runningBackend, Instance{Name: "win"})
	if err != nil || isFinished {
		t.Fatalf("got (%v, %v), want (false, nil)", isFinished, err)
	}

	queryErr := errors.New("query error")
	errBackend := &recordingBackend{errs: []error{queryErr}}
	isFinished, err = guest.IsRunnerDone(t.Context(), errBackend, Instance{Name: "win"})
	if !errors.Is(err, queryErr) || isFinished {
		t.Fatalf("got (%v, %v), want (false, queryErr)", isFinished, err)
	}

	logBackend := &recordingBackend{outputs: []string{"  win-log  \r\n"}}
	logText := guest.ReadRunnerLog(t.Context(), logBackend, Instance{Name: "win"})
	if logText != "win-log" || !strings.Contains(logBackend.scripts[0], windowsTask) {
		t.Errorf("got log %q with script %q", logText, logBackend.scripts[0])
	}
}

func TestWaitForRunnerEndReturnsTimeoutWhenContextCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	err := waitForRunnerEnd(ctx, PosixGuest{}, &recordingBackend{}, Instance{Name: "job"}, 10*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "did not end") {
		t.Fatalf("got %v, want timeout error", err)
	}
}
