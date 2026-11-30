package main

import (
	"context"
	"strings"
	"testing"
)

type recordingBackend struct {
	Backend
	scripts []string
	input   []string
}

func (b *recordingBackend) RunCommand(_ context.Context, _ Instance, script, stdin string) (string, error) {
	b.scripts = append(b.scripts, script)
	b.input = append(b.input, stdin)
	return "", nil
}

func TestQuoteShellTextKeepsASingleQuote(t *testing.T) {
	if got, want := quoteShellText("it's"), `'it'\''s'`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestMacGuestStartsTheRunnerInTheSessionOfTheUser(t *testing.T) {
	backend := &recordingBackend{}
	guest := PosixGuest{RunnerDir: "/Users/admin/actions-runner", InSession: true}
	if err := guest.StartRunner(context.Background(), backend, Instance{Name: "job"}, "secret-config"); err != nil {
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
		{"no output", "", false},
	}
	for _, c := range cases {
		if got := hasTaskFinished(c.listing); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}
