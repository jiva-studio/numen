package toolbridge_test

import (
	"slices"
	"testing"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

func TestADroppedListingIsAskedOfThatPluginAgain(t *testing.T) {
	orchard := &toolPlugin{tools: []*v1.PluginTool{{Name: "tree_count", Effect: v1.ToolEffect_TOOL_EFFECT_READ_ONLY}}}
	host := newPluginHost(t, map[string]*toolPlugin{
		gardenPlugin:  {tools: []*v1.PluginTool{{Name: "bed_list", Effect: v1.ToolEffect_TOOL_EFFECT_READ_ONLY}}},
		orchardPlugin: orchard,
	})
	catalog := newCatalog(host, filesIn(t, ""))
	catalog.ListTools(t.Context(), callerPlugin)
	host.takeStarts()

	orchard.setTools(&v1.PluginTool{Name: "tree_plant", Effect: v1.ToolEffect_TOOL_EFFECT_READ_ONLY})
	kept := getNames(catalog.ListTools(t.Context(), callerPlugin))
	catalog.DropListing(orchardPlugin)
	listed := getNames(catalog.ListTools(t.Context(), callerPlugin))

	if !slices.Contains(kept, "tree_count") {
		t.Errorf("before the drop the listing gave %v, want the kept tree_count", kept)
	}
	if !slices.Equal(listed, []string{"bed_list", "tree_plant"}) {
		t.Errorf("after the drop the listing gave %v, want the tools the orchard lists now", listed)
	}
	if starts := host.takeStarts(); !slices.Equal(starts, []string{orchardPlugin}) {
		t.Errorf("the listings started %v, want the orchard once, after the drop", starts)
	}
}

func TestAListingDroppedInOneProcessIsAskedAgainInTheNext(t *testing.T) {
	dir := t.TempDir()
	orchard := &toolPlugin{tools: []*v1.PluginTool{{Name: "tree_count", Effect: v1.ToolEffect_TOOL_EFFECT_READ_ONLY}}}
	host := newPluginHost(t, map[string]*toolPlugin{orchardPlugin: orchard})
	first := newCatalog(host, filesIn(t, dir))
	first.ListTools(t.Context(), callerPlugin)
	first.DropListing(orchardPlugin)
	orchard.setTools(&v1.PluginTool{Name: "tree_plant", Effect: v1.ToolEffect_TOOL_EFFECT_READ_ONLY})
	host.takeStarts()

	listed := getNames(newCatalog(host, filesIn(t, dir)).ListTools(t.Context(), callerPlugin))

	if !slices.Equal(listed, []string{"tree_plant"}) {
		t.Errorf("the next process listed %v, want the tools the orchard lists now", listed)
	}
	if starts := host.takeStarts(); !slices.Equal(starts, []string{orchardPlugin}) {
		t.Errorf("the next process started %v, want the orchard", starts)
	}
}

func TestAListingDuringWhichThePluginDroppedItIsAskedAgain(t *testing.T) {
	orchard := &toolPlugin{tools: []*v1.PluginTool{{Name: "tree_count", Effect: v1.ToolEffect_TOOL_EFFECT_READ_ONLY}}}
	host := newPluginHost(t, map[string]*toolPlugin{orchardPlugin: orchard})
	catalog := newCatalog(host, filesIn(t, ""))
	orchard.setOnList(func() { catalog.DropListing(orchardPlugin) })
	catalog.ListTools(t.Context(), callerPlugin)
	orchard.setOnList(nil)
	host.takeStarts()

	catalog.ListTools(t.Context(), callerPlugin)

	if starts := host.takeStarts(); !slices.Equal(starts, []string{orchardPlugin}) {
		t.Errorf("the listing after a drop during the first started %v, want the orchard", starts)
	}
}

func TestDroppingAllListingsAsksEveryPluginAgainInTheNextProcessToo(t *testing.T) {
	dir := t.TempDir()
	host := newPluginHost(t, map[string]*toolPlugin{
		gardenPlugin:  {tools: []*v1.PluginTool{{Name: "bed_list", Effect: v1.ToolEffect_TOOL_EFFECT_READ_ONLY}}},
		orchardPlugin: {tools: []*v1.PluginTool{{Name: "tree_count", Effect: v1.ToolEffect_TOOL_EFFECT_READ_ONLY}}},
	})
	newCatalog(host, filesIn(t, dir)).ListTools(t.Context(), callerPlugin)
	host.takeStarts()

	newCatalog(host, filesIn(t, dir)).DropListings()
	newCatalog(host, filesIn(t, dir)).ListTools(t.Context(), callerPlugin)

	starts := host.takeStarts()
	slices.Sort(starts)
	if !slices.Equal(starts, []string{gardenPlugin, orchardPlugin}) {
		t.Errorf("the listing after the drop started %v, want the garden and the orchard", starts)
	}
}
