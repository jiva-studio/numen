// Package pluginhelp reads the help the installed plugins bring, without starting them.
package pluginhelp

import (
	"context"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

// Plugins are the installed plugins, the disabled ones included.
type Plugins interface {
	ListPlugins() []manifest.DiscoveredPlugin
	IsPluginEnabled(pluginID string) bool
}

// Files reads the help files of the plugins.
type Files interface {
	ReadHelpFile(installed manifest.DiscoveredPlugin, file string) (string, error)
}

// ListTopics lists the topics of the help of the installed plugins.
type ListTopics struct {
	plugins Plugins
	files   Files
	target  string
}

// NewListTopics lists the topics the plugins have for the application target.
func NewListTopics(plugins Plugins, files Files, target string) *ListTopics {
	return &ListTopics{plugins: plugins, files: files, target: target}
}

// Execute returns the topics in the order of the plugins and of each manifest. A topic whose file
// cannot be read is left out.
func (u *ListTopics) Execute(context.Context) []plugin.HelpTopic {
	var topics []plugin.HelpTopic
	for _, installed := range u.plugins.ListPlugins() {
		for _, declared := range installed.Manifest.Contributes.Help {
			if !declared.Targets.CanRunIn(u.target) {
				continue
			}
			if _, err := u.files.ReadHelpFile(installed, declared.File); err != nil {
				continue
			}
			topics = append(topics, newTopic(u.plugins, installed, declared))
		}
	}
	return topics
}

func newTopic(plugins Plugins, installed manifest.DiscoveredPlugin, declared manifest.HelpTopic) plugin.HelpTopic {
	return plugin.HelpTopic{
		PluginID:    installed.Manifest.ID,
		PluginName:  installed.EnglishTexts.GetText(installed.Manifest.Name),
		ID:          declared.ID,
		Title:       declared.Title,
		Description: declared.Description,
		IsEnabled:   plugins.IsPluginEnabled(installed.Manifest.ID),
	}
}
