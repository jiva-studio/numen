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
	script := backend.scripts[0]
	for _, want := range []string{`launchctl asuser "$(id -u)"`, "/Users/admin/actions-runner", "run.sh"} {
		if !strings.Contains(script, want) {
			t.Errorf("the script lacks %q: %s", want, script)
		}
	}
	if strings.Contains(script, "secret-config") {
		t.Error("the configuration is in the command line")
	}
	if backend.input[0] != "secret-config" {
		t.Errorf("the configuration is not sent on the input: %q", backend.input[0])
	}
}
