package service

import (
	"errors"
	"maps"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/command"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/readers-pdf/backend/internal/testsupport"
)

func newTestCommands(t *testing.T, space *testsupport.Space) (*command.Registry, func()) {
	t.Helper()
	writer := testsupport.NewWriter(t, testsupport.NewSpaces(space), testsupport.NewQueue(), testsupport.NewWorkers(t))
	commands, err := newCommands(writer)
	if err != nil {
		t.Fatal(err)
	}
	return commands, writer.Wait
}

func TestTheHandlerOfCreateTextWritesTheTextLayerOfTheFile(t *testing.T) {
	space := testsupport.NewSpace("vault")
	space.Vault.SetFile("books/tiny.pdf", testsupport.ReadFixture(t, "tiny.pdf"))
	commands, wait := newTestCommands(t, space)

	result, err := commands.RunCommand(t.Context(), command.Request{Command: command.CreateText, Path: "books/tiny.pdf"})
	wait()

	if err != nil || result.Message != "command.extractText" || !maps.Equal(result.Params, map[string]string{"file": "tiny.pdf"}) || result.OpenedPath != "" {
		t.Errorf("the handler answered %+v (%v), want the key command.extractText with the name of the file", result, err)
	}
	if puts := space.Texts.ListPuts(); len(puts) != 1 || puts[0].Path != "books/tiny.pdf" {
		t.Errorf("the versions are %+v, want the text layer of books/tiny.pdf", puts)
	}
}

func TestTheHandlerOfCreateTextNeedsAFileAndAShownVault(t *testing.T) {
	space := testsupport.NewSpace("vault")
	commands, _ := newTestCommands(t, space)

	if _, err := commands.RunCommand(t.Context(), command.Request{Command: command.CreateText}); !errors.Is(err, command.ErrBadArguments) {
		t.Errorf("a run over no file answered %v, want ErrBadArguments", err)
	}
	space.Vault.SetError("GetVault", host.ErrNoVault)
	if _, err := commands.RunCommand(t.Context(), command.Request{Command: command.CreateText, Path: "books/tiny.pdf"}); !errors.Is(err, host.ErrNoVault) {
		t.Errorf("a run with no shown vault answered %v, want ErrNoVault", err)
	}
}
