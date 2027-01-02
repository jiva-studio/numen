package service_test

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
)

func getToolEffects() map[string]tools.Effect {
	return map[string]tools.Effect{
		"note_read": tools.ReadOnly, "note_heading_list": tools.ReadOnly, "note_search": tools.ReadOnly, "note_list": tools.ReadOnly,
		"note_title_list": tools.ReadOnly, "note_resolve": tools.ReadOnly,
		"note_create": tools.ReadWrite, "note_write": tools.ReadWrite, "note_edit": tools.ReadWrite,
		"note_rename": tools.ReadWrite, "note_move": tools.ReadWrite, "note_remove": tools.ReadWrite,
		"link_list": tools.ReadOnly, "link_add": tools.ReadWrite, "link_update": tools.ReadWrite, "link_remove": tools.ReadWrite,
		"library_search": tools.ReadOnly, "library_read": tools.ReadOnly,
		"library_query": tools.ReadOnly, "library_query_results": tools.ReadOnly,
		"vault_get": tools.ReadOnly, "vault_list": tools.ReadOnly, "vault_problem_list": tools.ReadOnly,
		"vault_add": tools.ReadWrite, "vault_rename": tools.ReadWrite, "vault_open": tools.ReadWrite,
		"help_search": tools.ReadOnly,
	}
}

func getEffects(t *testing.T, registry *tools.Registry) map[string]tools.Effect {
	t.Helper()
	listing, err := registry.ListTools(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	effects := map[string]tools.Effect{}
	for _, tool := range listing.Tools {
		effects[tool.Name] = tool.Effect
	}
	return effects
}

func TestTheRegistryListsEveryToolWithItsEffect(t *testing.T) {
	if got, want := getEffects(t, newToolHost(t).registry), getToolEffects(); !maps.Equal(got, want) {
		t.Errorf("the tools are %v, want %v", got, want)
	}
}

func TestToolsThatChangeTheVaultListAreNotListedWithoutOne(t *testing.T) {
	want := getToolEffects()
	for _, name := range []string{"vault_add", "vault_rename", "vault_open"} {
		delete(want, name)
	}
	if got := getEffects(t, newUnlistedToolHost(t).registry); !maps.Equal(got, want) {
		t.Errorf("the tools without a vault list are %v, want %v", got, want)
	}
}

func TestVaultListWithoutAVaultListReturnsTheVaultsOfTheHost(t *testing.T) {
	answer, failure := newUnlistedToolHost(t).call(t, tools.Call{VaultID: gardenID, Name: "vault_list", Arguments: []byte(`{}`)})
	if failure != "" {
		t.Fatal(failure)
	}
	want := `{"vaults":[{"id":"geology-vault","name":"Geology","path":"/vaults/geology","isCurrent":false},` +
		`{"id":"garden-vault","name":"Kitchen Garden","path":"/vaults/garden","isCurrent":true}]}`
	if string(answer) != want {
		t.Errorf("vault_list gave %s, want %s", answer, want)
	}
}

func TestACallOfAnyToolWithoutAVaultIsRejected(t *testing.T) {
	missing := getToolEffects()
	// The help belongs to the installation, so its call takes no vault.
	delete(missing, "help_search")
	for _, c := range getToolCases() {
		h := newToolHost(t)
		before := maps.Clone(h.vault.Notes)

		_, failure := h.call(t, tools.Call{Name: c.tool, Arguments: []byte(c.arguments), Context: c.context})

		if want := c.tool + ": the call names no vault"; failure != want {
			t.Errorf("%s naming no vault gave %q, want %q", c.tool, failure, want)
		}
		if calls := h.listCalls(); len(calls) != 0 || !maps.Equal(h.vault.Notes, before) {
			t.Errorf("%s naming no vault sent %+v to the host and left the notes %v", c.tool, calls, h.vault.Notes)
		}
		delete(missing, c.tool)
	}
	if len(missing) != 0 {
		t.Errorf("the tools %v have no case", slices.Sorted(maps.Keys(missing)))
	}
}

func TestACallWorksOnTheVaultItNames(t *testing.T) {
	h := newToolHost(t)
	h.library.Results = []host.SearchResult{{Path: "Physics.md", Text: "heron physics", Length: 13}}
	h.gardenLibrary.Results = []host.SearchResult{{Path: "Beds.md", Text: "heron beds", Length: 10}}

	for name, arguments := range map[string]string{"note_read": `{"path":"Beds.md"}`, "library_search": `{"query":"heron"}`} {
		answer, failure := h.call(t, tools.Call{VaultID: gardenID, Name: name, Arguments: []byte(arguments)})
		if failure != "" || !strings.Contains(string(answer), `"path":"Beds.md"`) || strings.Contains(string(answer), "Physics.md") {
			t.Errorf("%s naming the garden vault gave %s and the error %q, want Beds.md alone", name, answer, failure)
		}
	}
	if len(h.library.Calls) != 0 {
		t.Errorf("the library of the other vault got %+v", h.library.Calls)
	}
}

var errHost = errors.New("the host does not allow this")

func TestAnErrorOfTheHostFollowsTheNameOfTheTool(t *testing.T) {
	for name, arguments := range map[string]string{
		"note_rename":        `{"path":"Rocks/Basalt.md","title":"Granite"}`,
		"note_move":          `{"paths":["Rocks/Basalt.md"],"folder":"Archive"}`,
		"note_remove":        `{"paths":["Rocks/Basalt.md"]}`,
		"link_update":        `{"from":"Rocks/Basalt.md","address":"Granite"}`,
		"link_remove":        `{"from":"Rocks/Basalt.md","address":"Granite"}`,
		"vault_problem_list": `{"checks":["spelling"]}`,
		"vault_add":          `{"path":""}`,
		"vault_rename":       `{"vault":"garden-vault","name":""}`,
		"vault_open":         `{"vault":"garden-vault"}`,
	} {
		h := newToolHost(t)
		h.arranger.Err, h.vaults.Err = errHost, errHost
		if failure, want := h.getRejection(t, name, arguments), name+": "+errHost.Error(); failure != want {
			t.Errorf("%s gave %q, want %q", name, failure, want)
		}
	}
}

func TestAnErrorOfThePluginNamesTheToolOnce(t *testing.T) {
	for _, c := range []struct{ tool, arguments, want string }{
		{"vault_rename", `{"vault":"Desert","name":"Dunes"}`, `unknown vault "Desert"`},
		{"vault_open", `{"vault":""}`, "vault is required"},
		{"vault_open", `{"vault":"/vaults/geology"}`, "/vaults/geology is the current vault"},
		{"note_read", `{"path":"Rocks/Pumice.md"}`, "Rocks/Pumice.md cannot be read"},
		{"note_read", `{"path":""}`, "path is required"},
		{"note_write", `{"path":"","text":"Pumice floats."}`, "path is required"},
		{"note_create", `{"title":"Granite","folder":"/Rocks/","text":"Another."}`, "Rocks/Granite.md cannot be created"},
		{"note_heading_list", `{"path":"Rocks/Pumice.md"}`, "Rocks/Pumice.md cannot be read"},
		{"note_list", `{"limit":-1}`, "limit must not be negative"},
		{"note_resolve", `{"name":""}`, "name is required"},
		{"note_rename", `{"path":"","title":"Glass"}`, "path is required"},
		{"note_move", `{"paths":[],"folder":"Archive"}`, "paths is required"},
		{"note_move", `{"paths":["Minerals.md"],"folder":" "}`, "folder is empty"},
		{"note_remove", `{"paths":[]}`, "paths is required"},
		{"link_update", `{"from":"Rocks/Basalt.md","address":""}`, "address is required"},
		{"library_read", `{"path":"library/Old Scan.pdf"}`, "library/Old Scan.pdf has no text version"},
	} {
		t.Run(c.tool+" "+c.arguments, func(t *testing.T) {
			failure := newToolHost(t).getRejection(t, c.tool, c.arguments)
			if !strings.HasPrefix(failure, c.tool+": "+c.want) || strings.Count(failure, c.tool) != 1 {
				t.Errorf("the error is %q, want %s once and then %q", failure, c.tool, c.want)
			}
		})
	}
}

func TestABatchOfFiftyOneIsLeftToTheLimitOfTheHost(t *testing.T) {
	var paths, links []string
	for i := range 51 {
		paths = append(paths, fmt.Sprintf(`"Rocks/Pebble %d.md"`, i))
		links = append(links, fmt.Sprintf(`{"from":"Minerals.md","address":"Pebble %d","role":"jump"}`, i))
	}
	for name, arguments := range map[string]string{
		"note_move":   `{"folder":"Archive","paths":[` + strings.Join(paths, ",") + `]}`,
		"note_remove": `{"paths":[` + strings.Join(paths, ",") + `]}`,
		"link_add":    `{"links":[` + strings.Join(links, ",") + `]}`,
	} {
		h := newToolHost(t)
		h.arranger.Err = errHost
		if failure := h.getRejection(t, name, arguments); !strings.Contains(failure, errHost.Error()) {
			t.Errorf("%s of 51 gave the error %q, want the error of the host", name, failure)
		}
		if len(h.arranger.Calls) != 1 {
			t.Errorf("%s of 51 made %d calls, want one", name, len(h.arranger.Calls))
		}
	}
}
