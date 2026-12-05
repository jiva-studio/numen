package acpclient

import (
	"slices"

	"github.com/jiva-studio/numen/plugins/agents-acp/backend/acp"
)

// choice is the models and the reasoning levels an agent reports for a session, with the config options
// that set them.
type choice struct {
	models         []acp.Model
	current        string
	modelOption    string
	thoughtOption  string
	thoughtLevels  []acp.Level
	thoughtCurrent string
}

func (c *choice) hasModel(model string) bool {
	return slices.ContainsFunc(c.models, func(one acp.Model) bool { return one.ID == model })
}

func (c *choice) hasLevel(name string) bool {
	return slices.ContainsFunc(c.thoughtLevels, func(one acp.Level) bool { return one.Name == name })
}

func (c *choice) getListing() acp.SessionModels {
	return acp.SessionModels{Models: c.models, Current: c.current, Levels: c.thoughtLevels, Level: c.thoughtCurrent}
}

func (c *choice) readConfigOptions(options []configOption) {
	for _, option := range options {
		if option.Category == "thought_level" && option.Type == "select" {
			c.thoughtOption, c.thoughtCurrent, c.thoughtLevels = option.ID, option.CurrentValue, option.getLevels()
		}
		if option.Category == "model" && option.Type == "select" {
			c.modelOption, c.current, c.models = option.ID, option.CurrentValue, option.getModels()
		}
	}
}

// configOption is one session config option. A select option's values are listed alone or in
// groups.
type configOption struct {
	ID           string        `json:"id"`
	Category     string        `json:"category"`
	Type         string        `json:"type"`
	CurrentValue string        `json:"currentValue"`
	Options      []optionValue `json:"options"`
}

type optionValue struct {
	Value   string        `json:"value"`
	Name    string        `json:"name"`
	Options []optionValue `json:"options"`
}

func (o configOption) getModels() []acp.Model {
	var models []acp.Model
	var walk func([]optionValue)
	walk = func(values []optionValue) {
		for _, one := range values {
			if one.Value != "" {
				models = append(models, acp.Model{ID: one.Value, Name: one.Name})
			}
			walk(one.Options)
		}
	}
	walk(o.Options)
	return models
}

func (o configOption) getLevels() []acp.Level {
	var levels []acp.Level
	for _, one := range o.getModels() {
		title := one.Name
		if title == "" {
			title = one.ID
		}
		levels = append(levels, acp.Level{Name: one.ID, Title: title})
	}
	return levels
}
