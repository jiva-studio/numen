package plugincommand_test

import (
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/plugincommand"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/plugin/catalog/when"
)

func getMenuPluginIDs() []string {
	return []string{"org.example.atlas", "org.example.bare", "org.example.crash", "org.example.worker"}
}

// declaringPlugins declares a handler, a keybinding and a slot for each plugin of menuPlugins.
type declaringPlugins struct{ menuPlugins }

func (declaringPlugins) ListHandlers() []plugin.CommandEntry {
	var entries []plugin.CommandEntry
	for _, id := range getMenuPluginIDs() {
		entries = append(entries, plugin.CommandEntry{PluginID: id, Command: manifest.Command{ID: "app:file.open"}})
	}
	return entries
}

func (declaringPlugins) ListKeybindings() []plugin.KeybindingEntry {
	var entries []plugin.KeybindingEntry
	for _, id := range getMenuPluginIDs() {
		entries = append(entries, plugin.KeybindingEntry{PluginID: id, Keybinding: manifest.Keybinding{Command: id + ".run", Key: "ctrl+k"}})
	}
	return entries
}

func (declaringPlugins) ListSlotPoints() []plugin.SlotPointEntry {
	var entries []plugin.SlotPointEntry
	for _, id := range getMenuPluginIDs() {
		entries = append(entries, plugin.SlotPointEntry{PluginID: id})
	}
	return entries
}

func listPluginIDs[E any](entries []E, getID func(E) string) []string {
	ids := make([]string, 0, len(entries))
	for _, entry := range entries {
		ids = append(ids, getID(entry))
	}
	return ids
}

func TestTheHandlersKeybindingsAndSlotPointsAreListedForPluginsThatRun(t *testing.T) {
	plugins := declaringPlugins{}
	list := plugincommand.NewList(plugins, plugins, when.NewConditions())
	want := []string{"org.example.atlas", "org.example.worker"}

	if got := listPluginIDs(list.ExecuteHandlers(), func(e plugin.CommandEntry) string { return e.PluginID }); !slices.Equal(got, want) {
		t.Errorf("handlers of %v, want %v", got, want)
	}
	if got := listPluginIDs(list.ExecuteKeybindings(), func(e plugin.KeybindingEntry) string { return e.PluginID }); !slices.Equal(got, want) {
		t.Errorf("keybindings of %v, want %v", got, want)
	}
	if got := listPluginIDs(list.ExecuteSlotPoints(), func(e plugin.SlotPointEntry) string { return e.PluginID }); !slices.Equal(got, want) {
		t.Errorf("slot points of %v, want %v", got, want)
	}
}

// signedOutPlugins declares a handler of a backend that requires an identity, on a device that has none, beside a
// handler of a backend that requires nothing.
type signedOutPlugins struct{ declaringPlugins }

func (signedOutPlugins) ListHandlers() []plugin.CommandEntry {
	return []plugin.CommandEntry{
		{PluginID: "md.numen.connections.compute", Command: manifest.Command{ID: "app:file.createText", Title: "Transcribe"}},
		{PluginID: "md.numen.engines.transcription", Command: manifest.Command{ID: "app:file.createText", Title: "Transcribe"}},
	}
}

func (signedOutPlugins) GetParts(pluginID string) plugin.Parts {
	return plugin.Parts{HasBackend: true, HasUnmetRequirement: pluginID == "md.numen.connections.compute"}
}

func TestTheHandlerOfAPluginThatCannotStartWithoutAnIdentityIsNotListed(t *testing.T) {
	plugins := signedOutPlugins{}
	list := plugincommand.NewList(plugins, plugins, when.NewConditions())

	got := listPluginIDs(list.ExecuteHandlers(), func(e plugin.CommandEntry) string { return e.PluginID })

	if want := []string{"md.numen.engines.transcription"}; !slices.Equal(got, want) {
		t.Errorf("handlers of %v, want %v", got, want)
	}
}

func TestFindReturnsTheCommandOfTheIDAndNothingForAnUnknownOne(t *testing.T) {
	list := plugincommand.NewList(newDeclaredCommands(), nil, when.NewConditions())

	if found, isFound := list.Find("tidy"); !isFound || found.PluginID != "md.numen.a" || found.Command.ID != "tidy" {
		t.Errorf("Find(tidy) = (%+v, %v), want tidy of md.numen.a", found, isFound)
	}
	if found, isFound := list.Find("missing"); isFound {
		t.Errorf("Find(missing) = %+v, want nothing", found)
	}
}
