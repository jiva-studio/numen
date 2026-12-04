package manifest

import (
	"errors"
	"fmt"
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/catalog/when"
)

var (
	// ErrInvalidHandler is an entry of contributes.handlers declared wrongly.
	ErrInvalidHandler = errors.New("invalid handler")
	// ErrInvalidTrigger is an entry of contributes.triggers declared wrongly.
	ErrInvalidTrigger = errors.New("invalid trigger")
)

// Handler is the plugin's handler of a shared command of libs/shared/protocol/commands.json. The code of the
// plugin registers it under the full id of the command.
type Handler struct {
	Command string
	Title   string
	When    string
}

// Trigger runs the plugin's own handler of a shared command, or a command the plugin declares, over the
// file of an event.
type Trigger struct {
	Event   string
	Command string
	When    string
}

// Handlers are the plugin's handlers of shared commands.
type Handlers []Handler

// Get returns the plugin's handler of the shared command, and false where it has none.
func (h Handlers) Get(command string) (Handler, bool) {
	for _, declared := range h {
		if declared.Command == command {
			return declared, true
		}
	}
	return Handler{}, false
}

// ListIssues returns every rule the handlers break, one error each.
func (h Handlers) ListIssues() []error {
	var issues []error
	observed := map[string]bool{}
	for _, declared := range h {
		switch {
		case !IsSharedCommand(declared.Command):
			issues = append(issues, fmt.Errorf("%w: %q is no shared command", ErrInvalidHandler, declared.Command))
		case observed[declared.Command]:
			issues = append(issues, fmt.Errorf("%w: %q is handled twice", ErrInvalidHandler, declared.Command))
		}
		observed[declared.Command] = true
		if strings.TrimSpace(declared.Title) == "" {
			issues = append(issues, fmt.Errorf("%w: the handler of %q has no title", ErrInvalidHandler, declared.Command))
		}
		if _, err := when.Parse(declared.When); err != nil {
			issues = append(issues, fmt.Errorf("%w: the handler of %q: when: %w", ErrInvalidHandler, declared.Command, err))
		}
	}
	return issues
}

// Triggers are the triggers a plugin declares.
type Triggers []Trigger

// ListIssues returns every rule the triggers break, one error each, besides whether the plugin handles
// the command a trigger runs.
func (t Triggers) ListIssues() []error {
	var issues []error
	for _, declared := range t {
		if !IsEvent(declared.Event) {
			issues = append(issues, fmt.Errorf("%w: %q is no event", ErrInvalidTrigger, declared.Event))
		}
		if _, err := when.Parse(declared.When); err != nil {
			issues = append(issues, fmt.Errorf("%w: on %q: when: %w", ErrInvalidTrigger, declared.Event, err))
		}
	}
	return issues
}
