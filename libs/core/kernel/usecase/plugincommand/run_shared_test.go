package plugincommand_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/plugincommand"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/plugin/catalog/when"
)

const (
	nearEars   = "org.example.ears.near"
	farEars    = "org.example.ears.far"
	createText = "app:file.createText"
)

// speechPlugins are two plugins that transcribe a recording: the near one reads MP3, the far one every recording.
// failures are the answers of the runs.
type speechPlugins struct {
	declaredCommands
	chosen   string
	failures map[string]error
}

func (p *speechPlugins) ListHandlers() []plugin.CommandEntry {
	return []plugin.CommandEntry{
		{PluginID: farEars, Contracts: []string{"speech"}, Command: manifest.Command{ID: createText, Title: "Transcribe", When: "target.contentType.startsWith('audio/')"}},
		{PluginID: nearEars, Contracts: []string{"speech"}, Command: manifest.Command{ID: createText, Title: "Transcribe", When: "target.contentType == 'audio/mpeg'"}},
	}
}

func (p *speechPlugins) RunCommand(_ context.Context, call plugin.CommandCall) (plugin.CommandResult, error) {
	p.calls = append(p.calls, call)
	return plugin.CommandResult{}, p.failures[call.PluginID]
}

func (p *speechPlugins) GetWhenConfig() map[string]any {
	return map[string]any{"app": map[string]any{"speech": map[string]any{"provider": p.chosen}}}
}

func (p *speechPlugins) run(t *testing.T, call plugin.CommandCall) ([]string, error) {
	t.Helper()
	conditions := when.NewConditions()
	run := plugincommand.NewRunner(p, p, getTypes(), nil, p, conditions)
	call.Command = createText
	_, err := plugincommand.NewRunCommand(plugincommand.NewList(p, nil, conditions), run, nil).Execute(t.Context(), getVault(), call)
	var ran []string
	for _, one := range p.calls {
		ran = append(ran, one.PluginID)
	}
	return ran, err
}

func TestASharedCommandWithoutAPluginRunsInTheOneTheSettingsChoose(t *testing.T) {
	cases := map[string]struct {
		chosen, path string
		want         []string
	}{
		"the near plugin is chosen":                  {nearEars, "talks/a.mp3", []string{nearEars}},
		"the far plugin is chosen":                   {farEars, "talks/a.mp3", []string{farEars}},
		"a format the chosen plugin does not handle": {nearEars, "talks/a.wav", []string{farEars}},
	}
	for name, one := range cases {
		ran, err := (&speechPlugins{chosen: one.chosen}).run(t, plugin.CommandCall{Path: one.path})

		if err != nil || !slices.Equal(ran, one.want) {
			t.Errorf("%s: %v ran (%v), want %v", name, ran, err, one.want)
		}
	}
}

func TestTheOtherPluginRunsWhereTheChosenOneCannotStart(t *testing.T) {
	noModel := &plugin.CommandUnavailableError{Message: "the model is not there"}
	for chosen, other := range map[string]string{nearEars: farEars, farEars: nearEars} {
		plugins := &speechPlugins{chosen: chosen, failures: map[string]error{chosen: noModel}}

		ran, err := plugins.run(t, plugin.CommandCall{Path: "talks/a.mp3"})

		if err != nil || !slices.Equal(ran, []string{chosen, other}) {
			t.Errorf("with %s chosen %v ran (%v), want it and then %s", chosen, ran, err, other)
		}
	}
}

func TestTheReasonOfTheChosenPluginIsAnsweredWhereNoneCanStart(t *testing.T) {
	noModel := &plugin.CommandUnavailableError{Message: "the model is not there"}
	plugins := &speechPlugins{chosen: nearEars, failures: map[string]error{
		nearEars: noModel, farEars: &plugin.UnavailableError{PluginID: farEars, Reason: plugin.Failed},
	}}

	ran, err := plugins.run(t, plugin.CommandCall{Path: "talks/a.mp3"})

	if !errors.Is(err, noModel) || len(ran) != 2 {
		t.Errorf("%v ran and answered %v, want the reason of the chosen plugin", ran, err)
	}
}

func TestAPluginThatStartedAndFailedIsNotReplaced(t *testing.T) {
	failed := &plugin.CommandFailedError{Message: "the recording is being transcribed"}
	plugins := &speechPlugins{chosen: nearEars, failures: map[string]error{nearEars: failed}}

	ran, err := plugins.run(t, plugin.CommandCall{Path: "talks/a.mp3"})

	if !errors.Is(err, failed) || !slices.Equal(ran, []string{nearEars}) {
		t.Errorf("%v ran and answered %v, want the failure of the chosen plugin", ran, err)
	}
}

func TestTheOtherPluginRunsWhereTheNamedOneCannotStart(t *testing.T) {
	noModel := &plugin.CommandUnavailableError{Message: "the model is not there"}
	plugins := &speechPlugins{chosen: nearEars, failures: map[string]error{nearEars: noModel}}

	ran, err := plugins.run(t, plugin.CommandCall{PluginID: nearEars, ItemID: "near", Path: "talks/a.mp3"})

	if err != nil || !slices.Equal(ran, []string{nearEars, farEars}) {
		t.Errorf("%v ran (%v), want the named plugin and then the other", ran, err)
	}
	if item := plugins.calls[1].ItemID; item != "" {
		t.Errorf("the other plugin was given the item %q of the first", item)
	}
}

func TestTheReasonOfTheNamedPluginIsAnsweredWhereNoOtherHandlesTheFile(t *testing.T) {
	noModel := &plugin.CommandUnavailableError{Message: "the model is not there"}
	plugins := &speechPlugins{chosen: farEars, failures: map[string]error{farEars: noModel}}

	ran, err := plugins.run(t, plugin.CommandCall{PluginID: farEars, Path: "talks/a.wav"})

	if !errors.Is(err, noModel) || !slices.Equal(ran, []string{farEars}) {
		t.Errorf("%v ran and answered %v, want the reason of the named plugin", ran, err)
	}
}

func TestANamedPluginThatStartedAndFailedIsNotReplaced(t *testing.T) {
	failed := &plugin.CommandFailedError{Message: "the recording is being transcribed"}
	plugins := &speechPlugins{chosen: nearEars, failures: map[string]error{nearEars: failed}}

	ran, err := plugins.run(t, plugin.CommandCall{PluginID: nearEars, Path: "talks/a.mp3"})

	if !errors.Is(err, failed) || !slices.Equal(ran, []string{nearEars}) {
		t.Errorf("%v ran and answered %v, want the failure of the named plugin", ran, err)
	}
}

func TestAFileNoPluginHandlesRunsNothing(t *testing.T) {
	ran, err := (&speechPlugins{chosen: nearEars}).run(t, plugin.CommandCall{Path: "notes/a.md"})

	if !errors.Is(err, plugin.ErrBadArguments) || len(ran) != 0 {
		t.Errorf("%v ran and answered %v, want nothing run", ran, err)
	}
}

func TestFindHandlerPicksTheChosenProviderAndTheOtherWhereItDoesNotHandleTheFile(t *testing.T) {
	for _, one := range []struct{ chosen, path, want string }{
		{nearEars, "talks/a.mp3", nearEars},
		{farEars, "talks/a.mp3", farEars},
		{nearEars, "talks/a.wav", farEars},
	} {
		plugins, conditions := &speechPlugins{chosen: one.chosen}, when.NewConditions()
		run := plugincommand.NewRunner(plugins, plugins, getTypes(), nil, plugins, conditions)
		handlers := plugincommand.NewList(plugins, nil, conditions).ListSharedHandlers(createText)

		got, err := plugincommand.FindHandler(t.Context(), run, getVault(), handlers, "", one.path)

		if err != nil || got.PluginID != one.want {
			t.Errorf("with %s chosen %s is handled by %q (%v), want %s", one.chosen, one.path, got.PluginID, err, one.want)
		}
	}
}

func TestSeveralHandlersRemainWhereNoneIsChosen(t *testing.T) {
	plugins, conditions := &speechPlugins{}, when.NewConditions()
	run := plugincommand.NewRunner(plugins, plugins, getTypes(), nil, plugins, conditions)
	handlers := plugincommand.NewList(plugins, nil, conditions).ListSharedHandlers(createText)

	_, err := plugincommand.FindHandler(t.Context(), run, getVault(), handlers, "", "talks/a.mp3")

	var several *plugincommand.SeveralHandlersError
	if !errors.As(err, &several) || len(several.PluginIDs) != 2 {
		t.Errorf("got %v, want both plugins", err)
	}
}
