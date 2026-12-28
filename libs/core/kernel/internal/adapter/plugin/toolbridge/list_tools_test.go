package toolbridge_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

func newReadOnlyTool(name string, instructions ...string) *v1.PluginTool {
	return &v1.PluginTool{Name: name, Effect: v1.ToolEffect_TOOL_EFFECT_READ_ONLY, Instructions: instructions}
}

func TestListTools_ReturnsTheInstructionsOfEachToolInPluginIDOrder(t *testing.T) {
	const (
		openSentence   = "Open the bed with bed_open before you name a plant."
		findSentence   = "Find a plant with bed_find by its name."
		sharedSentence = "Close the bed with bed_close or bed_find when the work ends."
		countSentence  = "Count the trees with tree_count, one row at a time."
	)
	catalog := newCatalog(newPluginHost(t, map[string]*toolPlugin{
		orchardPlugin: {tools: []*v1.PluginTool{newReadOnlyTool("tree_count", countSentence)}},
		gardenPlugin: {tools: []*v1.PluginTool{
			newReadOnlyTool("bed_open", openSentence),
			newReadOnlyTool("bed_find", findSentence, sharedSentence),
			newReadOnlyTool("bed_close", sharedSentence),
		}},
	}), filesIn(t, ""))

	listed := catalog.ListTools(t.Context(), callerPlugin)

	if names := getNames(listed); !slices.Equal(names, []string{"bed_open", "bed_find", "bed_close", "tree_count"}) {
		t.Fatalf("the listed tools are %v", names)
	}
	want := [][]string{{openSentence}, {findSentence, sharedSentence}, {sharedSentence}, {countSentence}}
	for i, one := range listed {
		if !slices.Equal(one.GetInstructions(), want[i]) {
			t.Errorf("the instructions of %s are %q, want %q", one.GetName(), one.GetInstructions(), want[i])
		}
	}
}

func TestListTools_SkipsAPluginThatFailsToList(t *testing.T) {
	catalog := newCatalog(newPluginHost(t, map[string]*toolPlugin{
		gardenPlugin:  {tools: []*v1.PluginTool{newReadOnlyTool("bed_list")}, listErr: errors.New("the garden is locked")},
		orchardPlugin: {tools: []*v1.PluginTool{newReadOnlyTool("tree_count")}},
	}), filesIn(t, ""))

	if names := getNames(catalog.ListTools(t.Context(), callerPlugin)); !slices.Equal(names, []string{"tree_count"}) {
		t.Errorf("the listed tools are %v", names)
	}
}

func TestListTools_OmitsTheToolsOfTheCaller(t *testing.T) {
	catalog := newCatalog(newTwoPlugins(t), filesIn(t, ""))

	if names := getNames(catalog.ListTools(t.Context(), gardenPlugin)); !slices.Equal(names, []string{"tree_count"}) {
		t.Errorf("the listed tools are %v", names)
	}
}

func TestListTools_OmitsToolsThePluginHasNoPermissionFor(t *testing.T) {
	host := newPluginHost(t, map[string]*toolPlugin{gardenPlugin: {tools: []*v1.PluginTool{
		newReadOnlyTool("bed_list"),
		{Name: "bed_plant", Effect: v1.ToolEffect_TOOL_EFFECT_READ_WRITE},
		{Name: "bed_guess", Effect: v1.ToolEffect_TOOL_EFFECT_UNSPECIFIED},
	}}})
	host.setPermissions(callerPlugin, "vault:read", "vault:write")

	if names := getNames(newCatalog(host, filesIn(t, "")).ListTools(t.Context(), callerPlugin)); !slices.Equal(names, []string{"bed_list"}) {
		t.Errorf("the listed tools are %v", names)
	}
}

func TestListTools_StartsNoPluginWithoutTheToolsCapability(t *testing.T) {
	host := newTwoPlugins(t)
	host.infos[slices.IndexFunc(host.infos, func(info plugin.Info) bool { return info.ID == gardenPlugin })].Capabilities = nil

	if names := getNames(newCatalog(host, filesIn(t, "")).ListTools(t.Context(), callerPlugin)); !slices.Equal(names, []string{"tree_count"}) {
		t.Errorf("the listed tools are %v", names)
	}
	if starts := host.takeStarts(); !slices.Equal(starts, []string{orchardPlugin}) {
		t.Errorf("the listing started %v", starts)
	}
}
