//go:build numen_debug

package service

import (
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/command"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/plugins/tools-proofreading/backend/internal/adapter/model"
)

func TestTheMockMarksTheLinesTheGatesLetThrough(t *testing.T) {
	s := newScene()
	commands := s.newCommands(t, model.WithMock(failWith(connection.ErrNoConnection)))

	if _, err := commands.RunCommand(t.Context(), command.Request{Command: command.CreateText, Path: scanPath}); err != nil {
		t.Fatal(err)
	}

	want := `{"text":"A flywheel keeps energy ","selector":{"page":1}}
{"text":"in a rotor spinnig in a vacum. ` + model.MockMark + `\n\n","selector":{"page":1}}
{"text":"Pumped storage lifts water. ` + model.MockMark + `\n\n","selector":{"page":2}}
`
	if got := s.readPutText(t); got != want {
		t.Errorf("the corrected text is %s, want %s", got, want)
	}
}
