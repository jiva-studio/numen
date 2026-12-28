package service

import (
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/command"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
)

func TestTheHandlerOfCreateTextWritesTheTextOfTheBook(t *testing.T) {
	space, writer := newTextSpace(t)
	commands, err := newCommands(writer)
	if err != nil {
		t.Fatal(err)
	}

	result, err := commands.RunCommand(t.Context(), command.Request{Command: command.CreateText, Path: "books/book.epub"})
	writer.Wait()

	if err != nil || result.Message != "command.extractText" || result.Params["file"] != "book.epub" || result.OpenedPath != "" {
		t.Errorf("the handler answered %+v (%v), want the message that the text is extracted", result, err)
	}
	if paths := listPutPaths(space); !slices.Equal(paths, []string{"books/book.epub"}) {
		t.Errorf("the versions are of %q, want one of books/book.epub", paths)
	}
}

func TestTheHandlerOfCreateTextNeedsABookAndAShownVault(t *testing.T) {
	space, writer := newTextSpace(t)
	commands, err := newCommands(writer)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := commands.RunCommand(t.Context(), command.Request{Command: command.CreateText}); !errors.Is(err, command.ErrBadArguments) {
		t.Errorf("a run over no file answered %v, want ErrBadArguments", err)
	}
	space.Vault.SetError("GetVault", host.ErrNoVault)
	if _, err := commands.RunCommand(t.Context(), command.Request{Command: command.CreateText, Path: "books/book.epub"}); !errors.Is(err, host.ErrNoVault) {
		t.Errorf("a run with no shown vault answered %v, want ErrNoVault", err)
	}
}
