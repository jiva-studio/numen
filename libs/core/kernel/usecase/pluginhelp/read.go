package pluginhelp

import (
	"context"
	"fmt"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
)

// ReadTopic reads the text of one topic of the help.
type ReadTopic struct {
	plugins Plugins
	files   Files
	target  string
}

// NewReadTopic reads the topics the plugins have for the application target.
func NewReadTopic(plugins Plugins, files Files, target string) *ReadTopic {
	return &ReadTopic{plugins: plugins, files: files, target: target}
}

// Execute returns the topic topicID of the plugin pluginID with its text. A topic that no installed
// plugin has for the application, or whose file cannot be read, is plugin.ErrNoHelpTopic.
func (u *ReadTopic) Execute(_ context.Context, pluginID, topicID string) (plugin.HelpText, error) {
	for _, installed := range u.plugins.ListPlugins() {
		if installed.Manifest.ID != pluginID {
			continue
		}
		for _, declared := range installed.Manifest.Contributes.Help {
			if declared.ID != topicID || !declared.Targets.CanRunIn(u.target) {
				continue
			}
			text, err := u.files.ReadHelpFile(installed, declared.File)
			if err != nil {
				return plugin.HelpText{}, fmt.Errorf("%w: %w", plugin.ErrNoHelpTopic, err)
			}
			return plugin.HelpText{Topic: newTopic(u.plugins, installed, declared), Text: text}, nil
		}
	}
	return plugin.HelpText{}, fmt.Errorf("%w: %s/%s", plugin.ErrNoHelpTopic, pluginID, topicID)
}
