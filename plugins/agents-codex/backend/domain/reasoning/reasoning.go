// Package reasoning names the depths of reasoning Codex can be asked to work at.
package reasoning

import (
	"slices"
	"strings"
)

// Level is one depth of reasoning. A row chooses it by Name; Title is its key in the locale files of the plugin,
// or the name where the level is not a known one.
type Level struct {
	Name  string
	Title string
}

func listLevelNames() []string {
	return []string{"minimal", "low", "medium", "high", "xhigh", "max", "ultra"}
}

// NewLevel returns the level for a name.
func NewLevel(name string) Level {
	name = strings.ToLower(strings.TrimSpace(name))
	if !IsKnown(name) {
		return Level{Name: name, Title: name}
	}
	return Level{Name: name, Title: "reasoning." + name}
}

// IsKnown reports whether the name is one of the level names.
func IsKnown(name string) bool {
	return slices.Contains(listLevelNames(), strings.ToLower(strings.TrimSpace(name)))
}

// Sort orders the levels from the least reasoning to the most, a name outside the known ones last.
func Sort(levels []Level) {
	order := listLevelNames()
	rank := func(one Level) int {
		if place := slices.Index(order, one.Name); place >= 0 {
			return place
		}
		return len(order)
	}
	slices.SortStableFunc(levels, func(a, b Level) int { return rank(a) - rank(b) })
}

// Pick returns the requested level if levels contain it, else empty.
func Pick(levels []Level, requested string) string {
	if slices.ContainsFunc(levels, func(one Level) bool { return one.Name == requested }) {
		return requested
	}
	return ""
}

// HasLevel reports whether levels hold the level of the name.
func HasLevel(levels []Level, name string) bool {
	return slices.ContainsFunc(levels, func(one Level) bool { return one.Name == name })
}
