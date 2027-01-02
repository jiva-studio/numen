package manifest

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func newHelpTopic(id string, targets ...string) HelpTopic {
	return HelpTopic{ID: id, Title: "Tide tables", Description: "Read a tide table.", File: "help/tides.md", Targets: targets}
}

func listHelpIDs(topics HelpTopics) []string {
	var ids []string
	for _, topic := range topics {
		ids = append(ids, topic.ID+" "+strings.Join(topic.Targets, ","))
	}
	return ids
}

func TestValidHelpTopicsPassTheFilter(t *testing.T) {
	topics := HelpTopics{
		newHelpTopic("tides"),
		newHelpTopic("charts", "desktop.notes"),
		newHelpTopic("charts", "mobile.notes"),
	}

	valid, issues := topics.Filter(Targets{"desktop.notes", "mobile.notes"})

	if len(issues) != 0 || len(valid) != len(topics) {
		t.Errorf("kept %v with the issues %v, want every topic", listHelpIDs(valid), issues)
	}
}

func TestAPluginWithoutTargetsAcceptsATopicOfAnyTarget(t *testing.T) {
	if _, issues := (HelpTopics{newHelpTopic("tides", "mobile.notes")}).Filter(nil); len(issues) != 0 {
		t.Errorf("issues %v, want none", issues)
	}
}

func TestABadHelpTopicIsLeftOutAndTheOtherStays(t *testing.T) {
	change := func(edit func(*HelpTopic)) HelpTopic {
		topic := newHelpTopic("bad")
		edit(&topic)
		return topic
	}
	for name, one := range map[string]struct {
		topic HelpTopic
		want  string
	}{
		"id with a slash":             {change(func(h *HelpTopic) { h.ID = "a/b" }), "lowercase words"},
		"empty title":                 {change(func(h *HelpTopic) { h.Title = " " }), "title is empty"},
		"long title":                  {change(func(h *HelpTopic) { h.Title = strings.Repeat("ä", 81) }), "longer than 80"},
		"empty description":           {change(func(h *HelpTopic) { h.Description = "" }), "description is empty"},
		"long description":            {change(func(h *HelpTopic) { h.Description = strings.Repeat("a", 201) }), "longer than 200"},
		"file outside help":           {change(func(h *HelpTopic) { h.File = "README.md" }), "not inside the help folder"},
		"file that climbs out":        {change(func(h *HelpTopic) { h.File = "help/../README.md" }), "not a clean"},
		"file that is not Markdown":   {change(func(h *HelpTopic) { h.File = "help/tides.txt" }), "not a .md file"},
		"target the plugin has not":   {change(func(h *HelpTopic) { h.Targets = Targets{"mobile.notes"} }), `no target "mobile.notes"`},
		"second topic for a target":   {newHelpTopic("tides"), "declared twice"},
		"same id with a named target": {newHelpTopic("tides", "desktop.notes"), "declared twice"},
	} {
		t.Run(name, func(t *testing.T) {
			valid, issues := HelpTopics{newHelpTopic("tides"), one.topic}.Filter(Targets{"desktop.notes"})

			if want := []string{"tides "}; !slices.Equal(listHelpIDs(valid), want) {
				t.Errorf("kept %q, want %q", listHelpIDs(valid), want)
			}
			err := errors.Join(issues...)
			if !errors.Is(err, ErrInvalidContribution) || !strings.Contains(err.Error(), one.want) {
				t.Errorf("issues %v, want %q", err, one.want)
			}
		})
	}
}

func TestATitleOfEightyCharactersIsValid(t *testing.T) {
	topic := newHelpTopic("tides")
	topic.Title, topic.Description = strings.Repeat("ä", 80), strings.Repeat("ä", 200)

	if _, issues := (HelpTopics{topic}).Filter(nil); len(issues) != 0 {
		t.Errorf("issues %v, want none", issues)
	}
}
