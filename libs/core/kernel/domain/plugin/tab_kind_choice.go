package plugin

import (
	"slices"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/plugin/catalog/when"
	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/frontmatter"
)

// FilterUncontestedPlugins returns the enabled plugins whose contributions do not conflict with an earlier
// plugin.
func FilterUncontestedPlugins(enabled []manifest.DiscoveredPlugin) []manifest.DiscoveredPlugin {
	conflicting := map[string]bool{}
	for _, conflict := range manifest.ListContributionConflicts(enabled, manifest.CoreClaims{}) {
		conflicting[conflict.PluginID] = true
	}
	return slices.DeleteFunc(slices.Clone(enabled), func(one manifest.DiscoveredPlugin) bool {
		return conflicting[one.Manifest.ID]
	})
}

// ListTabKinds returns the tab kinds declared by enabled plugins, excluding any plugin whose
// contributions conflict with an earlier plugin.
func ListTabKinds(enabled []manifest.DiscoveredPlugin) []TabKindEntry {
	var found []TabKindEntry
	for _, one := range FilterUncontestedPlugins(enabled) {
		for _, kind := range one.Manifest.Contributes.TabKinds {
			found = append(found, TabKindEntry{PluginID: one.Manifest.ID, TabKind: kind})
		}
	}
	return found
}

// TabKindChoice gives notes the kind of tab they open in, from the tab kinds of the enabled plugins.
type TabKindChoice struct {
	conditions *when.Conditions
}

// NewTabKindChoice creates a tab kind choice that compiles each when condition once.
func NewTabKindChoice() *TabKindChoice {
	return &TabKindChoice{conditions: when.NewConditions()}
}

type parsedTabKind struct {
	entry     TabKindEntry
	condition when.Condition
	hasConfig bool
}

// HasConfigCondition reports whether any tab kind has a when condition that reads config.
func (c *TabKindChoice) HasConfigCondition(kinds []TabKindEntry) bool {
	for _, one := range c.parseTabKinds(kinds) {
		if one.hasConfig {
			return true
		}
	}
	return false
}

// ChooseMany gives the kind of tab each note in heads opens in: of the kinds whose when condition
// holds over the note, a default kind before an alternate one, and among those the one
// domain.ChooseHandler picks, the lower plugin id first. A kind without a condition takes no note.
// A nil config leaves a condition over config undecided. A path where no condition holds is omitted.
func (c *TabKindChoice) ChooseMany(
	kinds []TabKindEntry,
	contentTypes map[string]domain.ContentType,
	config map[string]any,
	heads map[string]frontmatter.Head,
) map[string]string {
	out := make(map[string]string, len(heads))
	if len(heads) == 0 {
		return out
	}
	parsed := c.parseTabKinds(kinds)
	if len(parsed) == 0 {
		return out
	}
	for path, head := range heads {
		contentType := contentTypes[path]
		if kind := chooseForNote(parsed, path, contentType, config, head); kind != "" {
			out[path] = kind
		}
	}
	return out
}

func (c *TabKindChoice) parseTabKinds(entries []TabKindEntry) []parsedTabKind {
	out := make([]parsedTabKind, 0, len(entries))
	for _, one := range entries {
		if one.TabKind.When == "" {
			continue
		}
		condition, err := c.conditions.Parse(one.TabKind.When)
		if err != nil {
			continue
		}
		out = append(out, parsedTabKind{
			entry:     one,
			condition: condition,
			hasConfig: slices.Contains(condition.ListNames(), "config"),
		})
	}
	return out
}

func chooseForNote(
	kinds []parsedTabKind, path string, contentType domain.ContentType, config map[string]any, head frontmatter.Head,
) string {
	values := NewTargetValues(path, false, contentType).WithNote(head.Type, head.Values).Get()
	if config != nil {
		values["config"] = config
	}
	var matching []domain.ContentHandler
	for _, one := range kinds {
		if one.condition.Evaluate(values) != when.True {
			continue
		}
		matching = append(matching, domain.ContentHandler{
			PluginID: one.entry.PluginID, ID: one.entry.TabKind.Kind, Type: domain.AnyContentType, Rank: one.entry.TabKind.Rank,
		})
	}
	if chosen, ok := domain.ChooseHandler(contentType, matching); ok {
		return chosen.ID
	}
	for index := range matching {
		matching[index].Rank = domain.RankDefault
	}
	chosen, _ := domain.ChooseHandler(contentType, matching)
	return chosen.ID
}
