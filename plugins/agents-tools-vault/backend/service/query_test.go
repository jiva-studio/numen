package service_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
)

func getTideFunctions() host.SearchFunctions {
	return host.SearchFunctions{Revision: "r1", Functions: []host.SearchFunction{
		{Name: "words", Kind: "function", Level: "chunk", Signatures: []string{"words(string) -> SearchResults"}, Description: "Finds passages that contain the words you give.", Example: `words("tide")`},
		{Name: "kind", Kind: "variable", Level: "document", Signatures: []string{"kind: string"}, Description: "The type of the file.", Example: `kind == "pdf"`},
		{Name: "top", Kind: "stage", Signatures: []string{"SearchResults.top(int) -> SearchResults"}, Description: "Keeps only the first results; give how many.", Example: `words("tide").top(10)`},
	}}
}

func TestTheDescriptionOfLibraryQueryNamesEveryFunction(t *testing.T) {
	h := newUnlistedToolHost(t)
	registry := buildRegistry(t, h.newTools(t).WithFunctionLister(h.library.ListSearchFunctions))
	h.library.Functions = getTideFunctions()

	listing, err := registry.ListTools(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	index := slices.IndexFunc(listing.Tools, func(one *tools.ToolInfo) bool { return one.GetName() == "library_query" })
	if index < 0 {
		t.Fatal("library_query is not listed")
	}
	description := listing.Tools[index].GetDescription()
	for _, f := range getTideFunctions().Functions {
		if !strings.Contains(description, f.Signatures[0]+": "+f.Description+" Example: "+f.Example) {
			t.Errorf("the description lacks %s or its example: %s", f.Signatures[0], description)
		}
	}
	if strings.Index(description, "top(int)") < strings.Index(description, "kind: string") {
		t.Error("the stages are not listed last")
	}
}

func TestTheDescriptionOfLibraryQueryNamesTheFunctionsOfEachListing(t *testing.T) {
	h := newUnlistedToolHost(t)
	registry := buildRegistry(t, h.newTools(t).WithFunctionLister(h.library.ListSearchFunctions))
	h.library.Functions = getTideFunctions()
	if _, err := registry.ListTools(t.Context()); err != nil {
		t.Fatal(err)
	}
	shelved := getTideFunctions()
	shelved.Revision = "r2"
	shelved.Functions = append(shelved.Functions, host.SearchFunction{
		Name: "shelved", Kind: "function", Level: "document", Signatures: []string{"shelved(string) -> bool"},
		Description: "notes on a shelf.", Example: `shelved("east")`,
	})
	h.library.Functions = shelved

	listing, err := registry.ListTools(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	index := slices.IndexFunc(listing.Tools, func(tool *tools.ToolInfo) bool { return tool.Name == "library_query" })
	if index < 0 || !strings.Contains(listing.Tools[index].Description, `shelved(string) -> bool: notes on a shelf. Example: shelved("east")`) {
		t.Errorf("the listing does not name shelved: %+v", listing.Tools)
	}
}
