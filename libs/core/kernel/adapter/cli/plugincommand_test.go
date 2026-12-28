package cli_test

import (
	"context"
	"errors"
	"path"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/cli"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/plugincommand"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// pluginCommands declares the commands it is given and records every call made to run one.
type pluginCommands struct {
	entries  []plugin.CommandEntry
	handlers []plugin.CommandEntry
	calls    []plugin.CommandCall
	locales  map[string]map[string]string
	answer   func(call plugin.CommandCall) (plugin.CommandResult, error)
}

func (p *pluginCommands) ListKeybindings() []plugin.KeybindingEntry { return nil }

func (p *pluginCommands) ListSlots() []plugin.SlotEntry { return nil }

func (p *pluginCommands) ListHandlers() []plugin.CommandEntry { return p.handlers }

func (p *pluginCommands) ListCommands() []plugin.CommandEntry { return p.entries }

func (p *pluginCommands) GetParts(pluginID string) plugin.Parts {
	return plugin.Parts{HasBackend: true, Locales: p.locales[pluginID]}
}

func (p *pluginCommands) RunCommand(_ context.Context, call plugin.CommandCall) (plugin.CommandResult, error) {
	p.calls = append(p.calls, call)
	if p.answer != nil {
		return p.answer(call)
	}
	return plugin.CommandResult{Message: "ran " + call.Command, OpenedPath: call.Path}, nil
}

func createPluginCommandDeps() (stubSession, *pluginCommands, *[]domain.Vault) {
	declared := &pluginCommands{entries: []plugin.CommandEntry{
		{PluginID: "org.example.sample", Command: manifest.Command{
			ID: "sample.create", Title: "Create a sample",
			Arguments: []manifest.CommandArgument{
				{Name: "title", Title: "Title", Type: "string", IsRequired: true},
				{Name: "folder", Title: "Folder", Type: "string"},
				{Name: "open", Title: "Open", Type: manifest.CommandArgumentBoolean},
			},
		}},
		{PluginID: "md.numen.pages", Command: manifest.Command{
			ID: "count-pages", Title: "Count the pages", When: "target.contentType == 'application/pdf'",
		}},
	}}
	var vaults []domain.Vault
	commands := newUseCases(declared, declared, fileTypes{".pdf": "application/pdf", ".wav": "audio/vnd.wave"}, nil)
	find := singleVaultList{getNotebook()}
	deps := stubSession{
		Vaults: createVaultList(getNotebook()),
		PluginCommands: func() cli.PluginCommands {
			return cli.PluginCommands{
				List: commands.List, ByName: plugincommand.NewRunByName(find),
				Open: func(_ context.Context, v domain.Vault) (plugincommand.Runner, func() error, error) {
					vaults = append(vaults, v)
					return commands.Run, nil, nil
				},
			}
		},
	}
	return deps, declared, &vaults
}

func TestPluginCommand_DeclaredCommandRunsWithArgumentFlags(t *testing.T) {
	deps, declared, vaults := createPluginCommandDeps()

	out, err := runWithDeps(deps, "sample.create", "notebook", "--title", "Verbs", "--open", "--folder=samples")

	if err != nil || out != "ran sample.create\n" {
		t.Fatalf("the command answered %q, %v", out, err)
	}
	if len(*vaults) != 1 || (*vaults)[0].ID != getNotebook().ID {
		t.Errorf("the plugins were opened over %+v", *vaults)
	}
	call := declared.calls[0]
	if call.PluginID != "org.example.sample" || call.Path != "" ||
		call.Arguments["title"] != "Verbs" || call.Arguments["folder"] != "samples" || call.Arguments["open"] != "true" {
		t.Errorf("the plugin was sent %+v", call)
	}
}

func TestPluginCommand_PrintsTheEnglishSentenceOfAKey(t *testing.T) {
	english := map[string]string{
		"en": `{"sample.created": "Created {title} in {folder}", "sample.locked": "The folder {folder} is locked"}`,
		"ru": `{"sample.created": "Создано: {title}, папка {folder}", "sample.locked": "Папка {folder} закрыта"}`,
	}
	params := map[string]string{"title": "Verbs", "folder": "samples"}
	for name, one := range map[string]struct {
		message string
		want    string
	}{
		"a key":                    {"sample.created", "Created Verbs in samples"},
		"a text that is not a key": {"no {folder} on the server", "no {folder} on the server"},
	} {
		t.Run(name, func(t *testing.T) {
			deps, declared, _ := createPluginCommandDeps()
			declared.locales = map[string]map[string]string{"org.example.sample": english}
			declared.answer = func(plugin.CommandCall) (plugin.CommandResult, error) {
				return plugin.CommandResult{Message: one.message, Params: params, OpenedPath: "samples/Verbs.md"}, nil
			}

			out, err := runWithDeps(deps, "sample.create", "notebook", "--title", "Verbs")

			if err != nil || out != one.want+"\nsamples/Verbs.md\n" {
				t.Errorf("the command answered %q, %v, want %q", out, err, one.want)
			}
		})
	}
	for name, one := range map[string]struct {
		message string
		want    string
	}{
		"a key of a failure":                    {"sample.locked", "The folder samples is locked"},
		"a text of a failure that is not a key": {"disk {folder} is full", "disk {folder} is full"},
	} {
		t.Run(name, func(t *testing.T) {
			deps, declared, _ := createPluginCommandDeps()
			declared.locales = map[string]map[string]string{"org.example.sample": english}
			declared.answer = func(plugin.CommandCall) (plugin.CommandResult, error) {
				return plugin.CommandResult{}, &plugin.CommandFailedError{Message: one.message, Params: params}
			}

			out, err := runWithDeps(deps, "sample.create", "notebook", "--title", "Verbs")

			if err == nil || err.Error() != one.want || out != "" {
				t.Errorf("the command answered %q, %v, want the failure %q", out, err, one.want)
			}
		})
	}
}

func TestPluginCommand_FileArgumentFollowsVault(t *testing.T) {
	deps, declared, _ := createPluginCommandDeps()

	out, err := runWithDeps(deps, "count-pages", "notebook", "books/Bees.pdf")

	if err != nil || out != "ran count-pages\nbooks/Bees.pdf\n" {
		t.Fatalf("the command answered %q, %v", out, err)
	}

	if declared.calls[0].Path != "books/Bees.pdf" {
		t.Errorf("the plugin was sent %+v", declared.calls[0])
	}
}

func TestPluginCommand_InvalidArgumentsPrintUsage(t *testing.T) {
	cases := map[string][]string{
		"no vault":                      {"sample.create"},
		"a file to a command over none": {"sample.create", "notebook", "a.md", "--title", "T"},
		"no file to a command over one": {"count-pages", "notebook"},
		"a flag it does not take":       {"sample.create", "notebook", "--title", "T", "--color", "red"},
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			deps, declared, vaults := createPluginCommandDeps()

			_, err := runWithDeps(deps, args...)

			if err == nil || !strings.HasPrefix(err.Error(), "usage: numen "+args[0]+" <vault>") {
				t.Errorf("the command answered %v", err)
			}
			if len(declared.calls) != 0 || len(*vaults) != 0 {
				t.Errorf("the plugin was sent %+v over %+v", declared.calls, *vaults)
			}
		})
	}
}

func TestACommandMissingARequiredArgumentRunsNothing(t *testing.T) {
	deps, declared, _ := createPluginCommandDeps()

	_, err := runWithDeps(deps, "sample.create", "notebook", "--folder", "samples")

	if !errors.Is(err, plugin.ErrBadArguments) || len(declared.calls) != 0 {
		t.Errorf("the command answered %v and sent %+v", err, declared.calls)
	}
}

func TestTheHelpListsTheCommandsThePluginsDeclare(t *testing.T) {
	deps, _, _ := createPluginCommandDeps()

	out, err := runWithDeps(deps, "help")

	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{
		"numen sample.create <vault> --title <string> [--folder <string>] [--open]",
		"numen count-pages <vault> <file>",
		"Count the pages",
	} {
		if !strings.Contains(out, line) {
			t.Errorf("the help does not say %q:\n%s", line, out)
		}
	}
}

func TestACommandNoPluginDeclaresIsUnknown(t *testing.T) {
	deps, _, _ := createPluginCommandDeps()

	_, err := runWithDeps(deps, "shred", "notebook")

	if err == nil || !strings.Contains(err.Error(), `unknown command "shred"`) {
		t.Errorf("the command answered %v", err)
	}
}

// The commands of a domain come from the plugin that owns it: without plugins the core's own command
// line neither runs nor mentions one.
func TestTheCoreHasNoCommandOfADomain(t *testing.T) {
	domainCommands := []string{"transcript.create", "recognition.create", "link.import", "proofreading.create"}
	deps := stubSession{Vaults: createVaultList(getNotebook())}

	help, err := runWithDeps(deps, "help")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range domainCommands {
		if strings.Contains(help, name) {
			t.Errorf("the help of the core mentions %q:\n%s", name, help)
		}
		if _, err := runWithDeps(deps, name, "notebook", "talks/lecture.wav"); err == nil ||
			!strings.Contains(err.Error(), `unknown command "`+name+`"`) {
			t.Errorf("the core answered %s with %v", name, err)
		}
	}
}

func TestADomainCommandRunsInThePluginThatDeclaresIt(t *testing.T) {
	declared := &pluginCommands{entries: []plugin.CommandEntry{{
		PluginID: "md.numen.engines.transcription",
		Command:  manifest.Command{ID: "transcript.create", Title: "Transcribe a recording", When: "target.contentType.startsWith('audio/')"},
	}}}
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

	help, err := runWithDeps(deps, "help")
	if err != nil || !strings.Contains(help, "numen transcript.create <vault> <file>\n      Transcribe a recording") {
		t.Fatalf("the help reads %q (%v)", help, err)
	}
	if _, err := runWithDeps(deps, "transcript.create", "notebook", "talks/lecture.wav"); err != nil {
		t.Fatal(err)
	}
	if len(declared.calls) != 1 || declared.calls[0].PluginID != "md.numen.engines.transcription" ||
		declared.calls[0].Path != "talks/lecture.wav" {
		t.Errorf("the plugin was sent %+v", declared.calls)
	}
}

// fileTypes gives a file the type of its lowercase extension.
type fileTypes map[string]domain.ContentType

func (f fileTypes) GetContentType(name string) domain.ContentType {
	if found, ok := f[strings.ToLower(path.Ext(name))]; ok {
		return found
	}
	return domain.UnknownContentType
}

func (f fileTypes) ListExtensions(mask domain.ContentType) []string {
	var out []string
	for extension, one := range f {
		if mask.IsMatch(one) {
			out = append(out, extension[1:])
		}
	}
	return out
}

func TestACommandOverNotesOfATypeIsTypedWithTheNote(t *testing.T) {
	declared := &pluginCommands{entries: []plugin.CommandEntry{{
		PluginID: "md.numen.links",
		Command:  manifest.Command{ID: "link.deleteVideo", Title: "Delete the copy", When: "target.noteType == 'link'"},
	}}}
	commands := newUseCases(declared, declared, fileTypes{}, nil)
	deps := stubSession{
		Vaults: createVaultList(getNotebook()),
		PluginCommands: func() cli.PluginCommands {
			return cli.PluginCommands{List: commands.List}
		},
	}

	help, err := runWithDeps(deps, "help")
	if err != nil || !strings.Contains(help, "numen link.deleteVideo <vault> <file>\n") {
		t.Fatalf("the help reads %q (%v)", help, err)
	}
}

func TestVersionCommandRequiresFile(t *testing.T) {
	declared := &pluginCommands{entries: []plugin.CommandEntry{{
		PluginID: "md.numen.tools.proofreading",
		Command:  manifest.Command{ID: "proofreading.create", Title: "Proofread", When: "version.isLive && version.kind != ''"},
	}}}
	commands := newUseCases(declared, declared, fileTypes{".wav": "audio/vnd.wave"}, nil)
	find := singleVaultList{getNotebook()}
	deps := stubSession{
		Vaults: createVaultList(getNotebook()),
		PluginCommands: func() cli.PluginCommands {
			return cli.PluginCommands{
				List: commands.List, ByName: plugincommand.NewRunByName(find),
				Open: func(context.Context, domain.Vault) (plugincommand.Runner, func() error, error) {
					return commands.Run, func() error { return nil }, nil
				},
			}
		},
	}

	help, err := runWithDeps(deps, "help")
	if err != nil || !strings.Contains(help, "numen proofreading.create <vault> <file>\n") {
		t.Fatalf("the help reads %q (%v)", help, err)
	}
	if _, err := runWithDeps(deps, "proofreading.create", "notebook", "talks/lecture.wav"); err != nil {
		t.Fatal(err)
	}
	if len(declared.calls) != 1 || declared.calls[0].Path != "talks/lecture.wav" {
		t.Errorf("the plugin was sent %+v", declared.calls)
	}
}
