package pluginmanifest

import (
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchquery"
	"github.com/jiva-studio/numen/libs/plugin/catalog/searchfunction"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

func shelfFunctions(names ...string) searchfunction.Set {
	declared := searchfunction.Set{Version: 1}
	for _, name := range names {
		declared.Functions = append(declared.Functions, searchfunction.Function{
			Name: name, Level: searchfunction.LevelDocument, Description: name, Example: name + "()",
		})
	}
	return declared
}

func TestGetSearchCatalog_AddsTheFunctionsOfEnabledUncontestedPlugins(t *testing.T) {
	host := &manifestHost{
		plugins: []manifest.DiscoveredPlugin{
			{Manifest: manifest.Manifest{ID: "org.example.shelf", Contributes: manifest.Contributes{SearchFunctions: shelfFunctions("shelved")}}},
			{Manifest: manifest.Manifest{ID: "org.example.off", Contributes: manifest.Contributes{SearchFunctions: shelfFunctions("hidden")}}},
			{Manifest: manifest.Manifest{ID: "org.example.copy", Contributes: manifest.Contributes{SearchFunctions: shelfFunctions("boxed", "shelved")}}},
		},
		disabled: map[string]bool{"org.example.off": true},
	}

	catalog := New(host).GetSearchCatalog()

	shelved, isShelvedFound := catalog.FindFunction("shelved")
	_, isHiddenFound := catalog.FindFunction("hidden")
	_, isBoxedFound := catalog.FindFunction("boxed")
	if !isShelvedFound || shelved.PluginID != "org.example.shelf" || isHiddenFound || isBoxedFound {
		t.Errorf("got shelved %+v (%v), hidden %v, boxed %v; want shelved of the shelf plugin only",
			shelved, isShelvedFound, isHiddenFound, isBoxedFound)
	}
}

func TestGetSearchCatalog_KeepsTheNamesAndTypesOfTheArguments(t *testing.T) {
	declared := shelfFunctions("onShelf")
	declared.Functions[0].Args = []searchfunction.Arg{
		{Name: "shelf", Type: searchfunction.ArgString},
		{Name: "row", Type: searchfunction.ArgInt},
		{Name: "isTop", Type: searchfunction.ArgBool},
	}
	host := &manifestHost{plugins: []manifest.DiscoveredPlugin{
		{Manifest: manifest.Manifest{ID: "org.example.shelf", Contributes: manifest.Contributes{SearchFunctions: declared}}},
	}}

	got, isFound := New(host).GetSearchCatalog().FindFunction("onShelf")

	wantTypes := []searchquery.ValueType{searchquery.TypeString, searchquery.TypeInt, searchquery.TypeBool}
	if !isFound || !slices.Equal(got.Args, wantTypes) || !slices.Equal(got.ArgNames, []string{"shelf", "row", "isTop"}) {
		t.Fatalf("got %+v (%v), want the arguments shelf string, row int, isTop bool", got, isFound)
	}
}
