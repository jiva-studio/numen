package cli_test

import (
	"context"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/cli"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/plugincommand"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func createSharedCommandDeps() (stubSession, *pluginCommands) {
	declared := &pluginCommands{handlers: []plugin.CommandEntry{
		{PluginID: "org.example.layers", Command: manifest.Command{
			ID: "app:file.createText", Title: "Extract text layer", When: "target.contentType == 'application/pdf'",
		}},
		{PluginID: "org.example.scans", Command: manifest.Command{
			ID: "app:file.createText", Title: "Recognize text", When: "target.contentType == 'application/pdf'",
		}},
		{PluginID: "org.example.ears", Command: manifest.Command{
			ID: "app:file.createText", Title: "Transcribe", When: "target.contentType.startsWith('audio/')",
		}},
	}}
	commands := newUseCases(declared, declared, fileTypes{".pdf": "application/pdf", ".wav": "audio/vnd.wave"}, nil)
	find := singleVaultList{getNotebook()}
	deps := stubSession{
		Vaults: createVaultList(getNotebook()),
		PluginCommands: func() cli.PluginCommands {
			return cli.PluginCommands{
				List: commands.List, ByName: plugincommand.NewRunByName(find),
				Open: func(context.Context, domain.Vault) (plugincommand.Runner, func() error, error) {
					return commands.Run, nil, nil
				},
			}
		},
	}
	return deps, declared
}

func TestASharedCommandRunsItsOneHandlerOverTheFile(t *testing.T) {
	deps, declared := createSharedCommandDeps()

	out, err := runWithDeps(deps, "app:file.createText", "notebook", "talks/lecture.wav")

	if err != nil || out != "ran app:file.createText\ntalks/lecture.wav\n" {
		t.Fatalf("the command answered %q, %v", out, err)
	}
	if len(declared.calls) != 1 || declared.calls[0].PluginID != "org.example.ears" ||
		declared.calls[0].Path != "talks/lecture.wav" {
		t.Errorf("the plugins were sent %+v", declared.calls)
	}
}

func TestASharedCommandPrintsTheEnglishSentenceOfThePluginThatRanIt(t *testing.T) {
	deps, declared := createSharedCommandDeps()
	declared.english = map[string]manifest.EnglishTexts{
		"org.example.layers": {"text.started": "Extracting the layer of {file}"},
		"org.example.scans":  {"text.started": "Recognizing {file}", "text.failed": "No page of {file} is readable"},
	}
	params := map[string]string{"file": "mill.pdf"}
	run := []string{"app:file.createText", "notebook", "scans/mill.pdf", "--plugin", "org.example.scans"}

	declared.answer = func(plugin.CommandCall) (plugin.CommandResult, error) {
		return plugin.CommandResult{Message: "text.started", Params: params}, nil
	}
	if out, err := runWithDeps(deps, run...); err != nil || out != "Recognizing mill.pdf\n" {
		t.Errorf("the command answered %q, %v", out, err)
	}

	declared.answer = func(plugin.CommandCall) (plugin.CommandResult, error) {
		return plugin.CommandResult{}, &plugin.CommandFailedError{Message: "text.failed", Params: params}
	}
	if _, err := runWithDeps(deps, run...); err == nil || err.Error() != "No page of mill.pdf is readable" {
		t.Errorf("the failed command answered %v", err)
	}
}

func TestASharedCommandWithNoPluginPickedPrintsTheSentenceOfThePluginThatRan(t *testing.T) {
	deps, declared := createSharedCommandDeps()
	declared.english = map[string]manifest.EnglishTexts{
		"org.example.layers": {"text.started": "Extracting the layer of {file}"},
		"org.example.ears":   {"text.started": "Transcribing {file}", "text.failed": "No speech in {file}"},
	}
	params := map[string]string{"file": "lecture.wav"}
	run := []string{"app:file.createText", "notebook", "talks/lecture.wav"}

	declared.answer = func(plugin.CommandCall) (plugin.CommandResult, error) {
		return plugin.CommandResult{Message: "text.started", Params: params}, nil
	}
	if out, err := runWithDeps(deps, run...); err != nil || out != "Transcribing lecture.wav\n" {
		t.Errorf("the command answered %q, %v", out, err)
	}

	declared.answer = func(plugin.CommandCall) (plugin.CommandResult, error) {
		return plugin.CommandResult{}, &plugin.CommandFailedError{Message: "text.failed", Params: params}
	}
	if _, err := runWithDeps(deps, run...); err == nil || err.Error() != "No speech in lecture.wav" {
		t.Errorf("the failed command answered %v", err)
	}
}

func TestASharedCommandWithSeveralHandlersRunsThePluginPicked(t *testing.T) {
	deps, declared := createSharedCommandDeps()

	if _, err := runWithDeps(deps, "app:file.createText", "notebook", "scans/mill.pdf", "--plugin", "org.example.scans"); err != nil {
		t.Fatal(err)
	}
	if len(declared.calls) != 1 || declared.calls[0].PluginID != "org.example.scans" {
		t.Errorf("the plugins were sent %+v", declared.calls)
	}
}

func TestASharedCommandWithSeveralHandlersAndNoPluginPickedRunsNothing(t *testing.T) {
	deps, declared := createSharedCommandDeps()

	_, err := runWithDeps(deps, "app:file.createText", "notebook", "scans/mill.pdf")

	if err == nil || !strings.Contains(err.Error(), "--plugin") ||
		!strings.Contains(err.Error(), "org.example.layers") || !strings.Contains(err.Error(), "org.example.scans") {
		t.Errorf("the command answered %v", err)
	}
	if len(declared.calls) != 0 {
		t.Errorf("the plugins were sent %+v", declared.calls)
	}
}

func TestSharedCommand_FileWithoutHandlerRunsNothing(t *testing.T) {
	deps, declared := createSharedCommandDeps()

	_, err := runWithDeps(deps, "app:file.createText", "notebook", "notes/tide.md")

	if err == nil || len(declared.calls) != 0 {
		t.Errorf("the command answered %v and sent %+v", err, declared.calls)
	}
}

func TestTheHelpListsTheSharedCommandsAndTheirHandlers(t *testing.T) {
	deps, declared := createSharedCommandDeps()
	declared.handlers[0].Command.Title = "command.file.createText"
	declared.english = map[string]manifest.EnglishTexts{
		"org.example.layers": {"command.file.createText": "Extract text layer"},
	}

	out, err := runWithDeps(deps, "help")

	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{
		"numen app:file.createText <vault> <file> [--plugin <id>]",
		"Extract text layer (org.example.layers)",
		"Transcribe (org.example.ears)",
	} {
		if !strings.Contains(out, line) {
			t.Errorf("the help does not say %q:\n%s", line, out)
		}
	}
}
