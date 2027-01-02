package service_test

import (
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/internal/testsupport"
	"github.com/jiva-studio/numen/plugins/agents-tools-vault/backend/service"
)

const (
	geologyID = "geology-vault"
	gardenID  = "garden-vault"
)

const (
	basalt = "---\nid: 01H7X1234567890ABCDEFGHJKM\ntitle: Flood Basalt\n---\n" +
		"# Basalt\nA volcanic rock.\n## Origin\nLava cools.\n"
	granite  = "---\ntitle: Granite\n---\nA plutonic rock.\n"
	minerals = "Quartz and feldspar.\n"
	obsidian = "---\nlinks:\n  - to: Basalt\n    role: parent\n---\n"
)

// toolHost is the host of the tools: the geology vault most calls name, the garden vault beside it, and the registry
// of the tools over both.
type toolHost struct {
	vault         *testsupport.Vault
	arranger      *testsupport.Arranger
	library       *testsupport.Library
	gardenLibrary *testsupport.Library
	vaults        *testsupport.Vaults
	registry      *tools.Registry
}

func newToolHost(t *testing.T) toolHost {
	t.Helper()
	h := newUnlistedToolHost(t)
	h.registry = buildRegistry(t, h.newTools(t).WithVaultList(h.vaults))
	return h
}

func newUnlistedToolHost(t *testing.T) toolHost {
	t.Helper()
	h := toolHost{
		vault: testsupport.NewVault(map[string]string{
			"Rocks/Basalt.md": basalt, "Rocks/Granite.md": granite, "Minerals.md": minerals, "Archive/Obsidian.md": obsidian,
		}),
		arranger:      &testsupport.Arranger{},
		library:       &testsupport.Library{},
		gardenLibrary: &testsupport.Library{},
		vaults: &testsupport.Vaults{Entries: []host.VaultEntry{
			{Vault: domain.Vault{ID: geologyID, Name: "Geology", Path: "/vaults/geology"}},
			{Vault: domain.Vault{ID: gardenID, Name: "Kitchen Garden", Path: "/vaults/garden"}, IsMissing: true},
		}},
	}
	h.registry = buildRegistry(t, h.newTools(t))
	return h
}

func (h toolHost) newTools(t *testing.T) *service.Tools {
	t.Helper()
	vaults := map[domain.VaultID]*testsupport.Vault{
		"": h.vault, geologyID: h.vault,
		gardenID: testsupport.NewVault(map[string]string{"Beds.md": "Raised beds of oak.\n"}),
	}
	libraries := map[domain.VaultID]*testsupport.Library{geologyID: h.library, gardenID: h.gardenLibrary}
	getVault := func(id domain.VaultID) service.Vault {
		vault := vaults[id]
		if vault == nil {
			t.Fatalf("the plugin opened the vault %q", id)
		}
		return service.Vault{
			Files: vault, Writer: vault, Index: vault, Notes: vault, Links: h.arranger, Arranger: h.arranger,
			RelatedNotes: h.arranger, Problems: h.arranger, Editor: h.arranger, Selector: h.vaults.Select(id),
		}
	}
	getLibrary := func(id domain.VaultID) service.Library {
		library := libraries[id]
		if library == nil {
			t.Fatalf("the plugin opened the library of the vault %q", id)
		}
		return service.Library{Versions: library, Texts: library, Search: library, Queries: library}
	}
	topics := &testsupport.Help{
		Topics: []host.HelpTopic{{
			PluginID: "org.example.math", PluginName: "Math", ID: "math", Title: "Math",
			Description: "Write a formula or an equation.", IsEnabled: false,
		}, {
			PluginID: "org.example.birds", PluginName: "Birds", ID: "nests", Title: "Nests", Description: "Nests.", IsEnabled: true,
		}, {
			PluginID: "org.example.birds", PluginName: "Birds", ID: "songs", Title: "Songs", Description: "Songs.", IsEnabled: true,
		}, {
			PluginID: "org.example.birds", PluginName: "Birds", ID: "eggs", Title: "Eggs", Description: "Eggs.", IsEnabled: true,
		}},
		Texts: map[string]string{"org.example.math/math": "Write $x$."},
		Err:   nil,
	}
	return service.New(getVault).WithLibrary(getLibrary, host.SearchFunctions{}).WithHelp(topics)
}

func buildRegistry(t *testing.T, svc *service.Tools) *tools.Registry {
	t.Helper()
	registry, err := svc.BuildRegistry()
	if err != nil {
		t.Fatalf("registry: %v", err)
	}
	return registry
}

func (h toolHost) call(t *testing.T, call tools.Call) (answer []byte, failure string) {
	t.Helper()
	res, err := h.registry.InvokeTool(t.Context(), call)
	if err != nil {
		t.Fatalf("call %s: %v", call.Name, err)
	}
	if res.GetError() != tools.ErrorCodeUnspecified {
		t.Fatalf("call %s: error code %v", call.Name, res.GetError())
	}
	if res.GetResult().GetIsError() {
		return nil, res.GetResult().GetText()
	}
	return res.GetResult().GetStructured(), ""
}

func (h toolHost) getRejection(t *testing.T, name, arguments string) string {
	t.Helper()
	answer, failure := h.call(t, tools.Call{VaultID: geologyID, Name: name, Arguments: []byte(arguments)})
	if failure == "" {
		t.Fatalf("call %s %s was not rejected: %s", name, arguments, answer)
	}
	return failure
}

func (h toolHost) listCalls() []testsupport.Call {
	return slices.Concat(h.arranger.Calls, h.vaults.Calls, h.library.Calls, h.gardenLibrary.Calls)
}
