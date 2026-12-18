package plugincommand_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/plugincommand"
)

const (
	earsID   = "org.example.ears"
	audio    = "talks/a.mp3"
	pdf      = "scans/a.pdf"
	makeText = "app:file.createText"
)

type fileItemsBackend struct {
	readingPlugins
	items   []plugin.CommandItem
	queries []plugincommand.CommandID
	paths   []string
}

func (b *fileItemsBackend) GetParts(string) plugin.Parts {
	return plugin.Parts{HasBackend: true, Name: "Ears"}
}

func (b *fileItemsBackend) ListFileItems(_ context.Context, pluginID, command, path string) ([]plugin.CommandItem, error) {
	b.queries = append(b.queries, plugincommand.CommandID{PluginID: pluginID, Command: command})
	b.paths = append(b.paths, path)
	return b.items, nil
}

func TestFileCommandListsItemsOverMatchingFileAndRunsPickedItem(t *testing.T) {
	backend := &fileItemsBackend{items: []plugin.CommandItem{{ID: "device", Title: "On this device"}}}
	use := newUseCases(backend, backend, getTypes())
	list := plugincommand.NewListItems(use.List, nil, use.Run, backend)
	command := plugincommand.CommandID{PluginID: earsID, Command: makeText}
	commands := []plugincommand.CommandID{command}

	for _, path := range []string{"", pdf} {
		want := []plugincommand.ItemList{{CommandID: command}}
		if got := list.Execute(t.Context(), getVault(), path, commands); !reflect.DeepEqual(got, want) {
			t.Errorf("items for %q = %+v, want %+v", path, got, want)
		}
	}

	got := list.Execute(t.Context(), getVault(), audio, commands)
	want := []plugincommand.ItemList{{CommandID: command, Items: []plugincommand.Item{
		{ID: "device", Title: "On this device", Detail: "Ears"},
	}}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("items for %q = %+v, want %+v", audio, got, want)
	}
	if !reflect.DeepEqual(backend.queries, commands) || !reflect.DeepEqual(backend.paths, []string{audio}) {
		t.Errorf("backend listed %+v over %v, want %+v over %q", backend.queries, backend.paths, commands, audio)
	}

	picked := plugin.CommandCall{PluginID: earsID, Command: makeText, Path: audio, ItemID: got[0].Items[0].ID}
	if _, err := use.RunCommand.Execute(t.Context(), getVault(), picked); err != nil {
		t.Fatal(err)
	}
	if len(backend.calls) != 1 || backend.calls[0].PluginID != picked.PluginID || backend.calls[0].ItemID != picked.ItemID {
		t.Errorf("backend ran %+v, want %+v", backend.calls, picked)
	}
}

func TestFileCommandDistinguishesLegacyHandlerFromAnEmptyList(t *testing.T) {
	backend := &fileItemsBackend{}
	use := newUseCases(backend, backend, getTypes())
	list := plugincommand.NewListItems(use.List, nil, use.Run, backend)
	command := plugincommand.CommandID{PluginID: earsID, Command: makeText}

	if got := list.Execute(t.Context(), getVault(), audio, []plugincommand.CommandID{command})[0]; !got.UsesDefaultItem || len(got.Items) != 0 || got.Err != nil {
		t.Errorf("legacy handler items = %+v, want default item", got)
	}
	backend.items = []plugin.CommandItem{}
	if got := list.Execute(t.Context(), getVault(), audio, []plugincommand.CommandID{command})[0]; got.UsesDefaultItem || len(got.Items) != 0 || got.Err != nil {
		t.Errorf("item listing handler items = %+v, want empty list", got)
	}
}
