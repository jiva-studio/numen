package plugin

import (
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// Parts is what one plugin has and whether the host runs it. TextKinds holds the declared titles by kind.
type Parts struct {
	HasBackend          bool
	HasFrontend         bool
	IsSuspended         bool
	HasUnmetRequirement bool
	Name                string
	TextKinds           map[string]string
	EnglishTexts        manifest.EnglishTexts
}

// CommandCall is one run of a command, checked against its declaration. Paths, set by a trigger on
// note.frontmatterChanged in place of Path, are the notes the one run covers.
type CommandCall struct {
	PluginID  string
	Command   string
	Path      string
	Paths     []string
	Arguments map[string]string
	ItemID    string
}

// CommandItem is an item a plugin backend offers over a file. Title is a key of the locale files of the plugin with
// the values of Params, or a text.
type CommandItem struct {
	ID     string
	Title  string
	Params map[string]string
}

type CommandResult struct {
	PluginID   string
	Message    string
	Params     map[string]string
	OpenedPath string
}

// CommandFailedError is a command the plugin ran and that failed, with the plugin's message.
type CommandFailedError struct {
	PluginID string
	Message  string
	Params   map[string]string
}

// Error returns the plugin's message.
func (e *CommandFailedError) Error() string {
	return e.Message
}

// CommandUnavailableError is a command its plugin answered as one it cannot start now, with the message of the
// plugin. It is domain.ErrUnavailable.
type CommandUnavailableError struct {
	PluginID string
	Message  string
	Params   map[string]string
}

// Error returns the plugin's message.
func (e *CommandUnavailableError) Error() string {
	return e.Message
}

// Is reports whether the target is domain.ErrUnavailable.
func (e *CommandUnavailableError) Is(target error) bool { return target == domain.ErrUnavailable }
