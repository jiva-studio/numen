package plugin

import "errors"

// ErrNoHelpTopic is a topic of the help that no installed plugin has for the application, or whose text cannot be read.
var ErrNoHelpTopic = errors.New("no such help topic")

// HelpTopic is one topic of the help of an installed plugin.
type HelpTopic struct {
	PluginID string
	// PluginName is the English name of the plugin.
	PluginName  string
	ID          string
	Title       string
	Description string
	// IsEnabled reports whether the plugin of the topic is enabled.
	IsEnabled bool
}

// HelpText is one topic of the help with its Markdown text.
type HelpText struct {
	Topic HelpTopic
	Text  string
}
