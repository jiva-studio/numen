package plugin_test

import (
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
)

func TestAPluginViewKeepsTheSpecificCallerOfARequest(t *testing.T) {
	for _, caller := range []plugin.Caller{
		{Who: plugin.WhoSearch},
		{PluginID: "atlas"},
		{ConnectionID: "local"},
		{Who: plugin.WhoWindow, PluginID: "atlas"},
	} {
		ctx := plugin.WithCaller(t.Context(), caller)
		got, ok := plugin.GetCaller(plugin.WithAskingPlugin(ctx, "viewer"))
		if !ok || got != caller {
			t.Errorf("caller %+v became %+v, present %v", caller, got, ok)
		}
	}
}

func TestAPluginViewIdentifiesItselfForAnUnattributedRequest(t *testing.T) {
	for _, caller := range []plugin.Caller{{}, {Who: plugin.WhoWindow}} {
		ctx := plugin.WithCaller(t.Context(), caller)
		got, ok := plugin.GetCaller(plugin.WithAskingPlugin(ctx, "viewer"))
		if !ok || got != (plugin.Caller{PluginID: "viewer"}) {
			t.Errorf("caller %+v became %+v, present %v, want viewer", caller, got, ok)
		}
	}
	if _, ok := plugin.GetCaller(plugin.WithCaller(t.Context(), plugin.Caller{})); ok {
		t.Error("an empty caller is present")
	}
}

func TestOnlyTheCallingProcessMatchesItsPluginID(t *testing.T) {
	view := plugin.WithAskingPlugin(t.Context(), "atlas")
	process := plugin.WithCallingProcess(view, "atlas")
	if plugin.IsCallingProcess(view, "") || plugin.IsCallingProcess(view, "atlas") ||
		plugin.IsCallingProcess(process, "other") || !plugin.IsCallingProcess(process, "atlas") {
		t.Error("only the call from the atlas process should match atlas")
	}
}

func TestCallTitleSeparatesWordsInTheLastPathElement(t *testing.T) {
	for path, want := range map[string]string{
		"/llm.ModelService/ListModels": "list models",
		"ReadURL":                      "read url",
		"URL":                          "url",
		"aB":                           "a b",
		"éTitre":                       "é titre",
		"plugin/get_file-name":         "get file name",
		"/a//b__c--d/":                 "b c d",
		"/":                            "",
	} {
		if got := plugin.GetCallTitle(path); got != want {
			t.Errorf("title of %q: %q, want %q", path, got, want)
		}
	}
}
