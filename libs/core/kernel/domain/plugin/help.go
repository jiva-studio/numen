package plugin

import "errors"

// ErrNoHelpTopic is a topic of the help that no installed plugin has for the application, or whose text cannot be read.
var ErrNoHelpTopic = errors.New("no such help topic")

// HelpTopic describes a topic without its text. Its ID is unique within one plugin.
type HelpTopic struct {
	PluginID    string
	PluginName  string
	ID          string
	Title       string
	Description string
	IsEnabled   bool
}

// HelpText is one topic of the help with its Markdown text.
type HelpText struct {
	Topic HelpTopic
	Text  string
}
